package subagent

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	sdk "github.com/MichaelKinsy/PiG/extensions/sdk"
)

const statusKey = "subagents"

type runState string

const (
	stateRunning runState = "running"
	stateDone    runState = "done"
	stateFailed  runState = "failed"
	stateAborted runState = "aborted"
)

// run is one subagent invocation. The registry owns the pointer; the dialog
// only ever sees copies.
type run struct {
	ID        int
	Role      string
	Prompt    string
	Cwd       string
	Started   time.Time
	Ended     time.Time
	State     runState
	Summary   string
	Err       string
	ToolCalls int
	LastTool  string
	SessionID string
	Source    string
	Stats     string
	Reused    bool
}

func (r run) duration() time.Duration {
	if r.Ended.IsZero() {
		return time.Since(r.Started)
	}
	return r.Ended.Sub(r.Started)
}

// registry keeps the runs of one extension instance. It is shared by the task
// tool and the dialog, so every field is guarded.
type registry struct {
	mu       sync.Mutex
	runs     []*run
	seq      int
	onChange func()
}

// maxRuns caps the log so a long session cannot grow without bound.
const maxRuns = 50

func newRegistry() *registry { return &registry{} }

func (g *registry) start(role, prompt, cwd, source string) *run {
	g.mu.Lock()
	g.seq++
	r := &run{ID: g.seq, Role: role, Prompt: prompt, Cwd: cwd, Source: source, Started: time.Now(), State: stateRunning}
	g.runs = append(g.runs, r)
	if over := len(g.runs) - maxRuns; over > 0 {
		kept := g.runs[:0]
		kept = append(kept, g.runs[over:]...)
		g.runs = kept
	}
	g.mu.Unlock()
	g.changed()
	return r
}

func (g *registry) update(id int, fn func(*run)) {
	g.mu.Lock()
	for _, r := range g.runs {
		if r.ID == id {
			fn(r)
			break
		}
	}
	g.mu.Unlock()
	g.changed()
}

func (g *registry) setOnChange(fn func()) {
	g.mu.Lock()
	g.onChange = fn
	g.mu.Unlock()
}

// changed tells the open dialog that a run moved. It is called without the
// lock held: the callback renders, and Render reads the registry.
func (g *registry) changed() {
	g.mu.Lock()
	fn := g.onChange
	g.mu.Unlock()
	if fn != nil {
		fn()
	}
}

func (g *registry) snapshot() []run {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make([]run, len(g.runs))
	for i, r := range g.runs {
		out[i] = *r
	}
	return out
}

func (g *registry) running() []run {
	var out []run
	for _, r := range g.snapshot() {
		if r.State == stateRunning {
			out = append(out, r)
		}
	}
	return out
}

func (g *registry) statusLine() string {
	running := g.running()
	if len(running) == 0 {
		return ""
	}
	parts := make([]string, 0, len(running))
	for _, r := range running {
		line := fmt.Sprintf("%s #%d", r.Role, r.ID)
		if r.LastTool != "" {
			line += " " + r.LastTool
		}
		parts = append(parts, line)
	}
	sort.Strings(parts)
	return fmt.Sprintf("%d running: %s", len(running), strings.Join(parts, " · "))
}

// maxResultChars caps what one task puts into the parent's context. The full
// summary stays in the run log, where /subagents can paste it.
const maxResultChars = 6000

// task is the tool handler behind "task".
func task(ctx sdk.Context, reg *registry, sessions *pool, params map[string]any) (any, error) {
	name, _ := params["agent"].(string)
	configHome, _ := ctx.ConfigHome()
	agents := discoverAgents(ctx.Cwd(), configHome)
	role, ok := findAgent(agents, name)
	if !ok {
		return nil, fmt.Errorf("unknown agent %q: use one of %s", name, strings.Join(agentNames(agents), ", "))
	}
	prompt, _ := params["prompt"].(string)
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return nil, errors.New("prompt is required and must not be empty")
	}
	cwd, _ := params["cwd"].(string)
	if cwd == "" {
		cwd = ctx.Cwd()
	}
	if depth, maxDepth := ctx.ChildSessionDepth(); maxDepth > 0 && depth >= maxDepth {
		return nil, fmt.Errorf("subagent nesting limit reached: this session is already %d deep (max %d)", depth, maxDepth)
	}
	model, err := resolveModel(ctx, role.Model)
	if err != nil {
		return nil, err
	}

	r := reg.start(role.Name, prompt, cwd, role.Source)
	fail := func(err error) (any, error) {
		reg.update(r.ID, func(r *run) {
			r.State = stateFailed
			r.Err = err.Error()
			r.Ended = time.Now()
		})
		ctx.SetStatus(statusKey, reg.statusLine())
		return nil, err
	}

	// A reuse agent continues its warm session, so the previous transcript
	// becomes a cached prefix. Every other agent gets a clean session.
	key := role.Name + "\x00" + cwd
	print := fingerprint(role, cwd)
	var session *sdk.AgentSession
	reused := false
	if role.Reuse {
		sessions.sweep()
		session = sessions.take(key, print)
		reused = session != nil
	}
	if session == nil {
		session, err = ctx.CreateAgentSession(sdk.CreateAgentSessionOptions{
			Cwd:           cwd,
			Model:         model,
			ThinkingLevel: role.Thinking,
			Tools:         role.Tools,
			InMemory:      true,
			Resources: sdk.ResourceOptions{
				NoExtensions:             true,
				NoSkills:                 true,
				NoPromptTemplates:        true,
				AdditionalExtensionPaths: expandPaths(role.Extensions, cwd),
				SystemPrompt:             &role.Prompt,
				// The host's APPEND_SYSTEM.md talks about tools the child does
				// not have; an agent carries everything it needs.
				AppendSystemPrompt: []string{},
			},
		})
		if err != nil {
			return fail(fmt.Errorf("start %s subagent: %w", role.Name, err))
		}
		if len(role.Extensions) > 0 {
			if err := session.BindExtensions(); err != nil {
				session.Dispose()
				return fail(fmt.Errorf("start extensions for %s subagent: %w", role.Name, err))
			}
		}
	}
	reg.update(r.ID, func(r *run) { r.Reused = reused })

	unsubscribe := session.Subscribe(func(event map[string]any) {
		if event["type"] != "tool_execution_start" {
			return
		}
		toolName, _ := event["toolName"].(string)
		reg.update(r.ID, func(r *run) {
			r.ToolCalls++
			r.LastTool = toolName
		})
	})
	defer unsubscribe()

	runErr := promptWithProgress(ctx, reg, session, prompt)

	state, stateErr := session.State()
	summary := ""
	if stateErr == nil && state.LastAssistantText != nil {
		summary = strings.TrimSpace(*state.LastAssistantText)
	}
	if summary == "" {
		summary = lastAssistantTextFromMessages(session)
	}
	var stats *sdk.SessionStats
	if got, statsErr := session.GetSessionStats(); statsErr == nil {
		stats = &got
	}

	reg.update(r.ID, func(r *run) {
		r.Ended = time.Now()
		r.Summary = summary
		r.Stats = statsLine(stats)
		if stateErr == nil {
			r.SessionID = state.SessionID
		}
		switch {
		case runErr != nil:
			r.State = stateFailed
			r.Err = runErr.Error()
		case ctx.Err() != nil:
			r.State = stateAborted
		default:
			r.State = stateDone
		}
	})
	ctx.SetStatus(statusKey, reg.statusLine())

	// A warm session is only kept after a clean run: an errored or aborted run
	// may have left the transcript mid-tool-call.
	if role.Reuse && runErr == nil && ctx.Err() == nil {
		sessions.put(key, print, session)
	} else {
		session.Dispose()
	}

	if runErr != nil {
		return nil, fmt.Errorf("%s subagent #%d failed: %w", role.Name, r.ID, runErr)
	}
	if ctx.Err() != nil {
		return nil, fmt.Errorf("%s subagent #%d aborted", role.Name, r.ID)
	}
	return formatResult(role.Name, r.ID, time.Since(r.Started), summary, r.ToolCalls, reused), nil
}

// promptWithProgress runs the prompt on its own goroutine and joins it before
// returning, so the status line can follow the run without leaking work.
func promptWithProgress(ctx sdk.Context, reg *registry, session *sdk.AgentSession, prompt string) error {
	runCtx, cancel := handlerSignal(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- session.Prompt(runCtx, prompt, sdk.PromptOptions{
			ExpandPromptTemplates: sdk.Bool(false),
			Source:                "extension",
		})
	}()

	ticker := time.NewTicker(1500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case err := <-done:
			return err
		case <-ctx.Done():
			_ = session.Abort()
			<-done
			return nil
		case <-ticker.C:
			ctx.SetStatus(statusKey, reg.statusLine())
		}
	}
}

// handlerSignal turns the handler's cancellation into a context.Context the
// child session accepts. The goroutine ends when either side does.
func handlerSignal(ctx sdk.Context) (context.Context, context.CancelFunc) {
	runCtx, cancel := context.WithCancel(context.Background())
	done := ctx.Done()
	if done == nil {
		return runCtx, cancel
	}
	go func() {
		select {
		case <-done:
			cancel()
		case <-runCtx.Done():
		}
	}()
	return runCtx, cancel
}

// resolveModel turns an agent's model field into a model object. A bare id is
// matched against the available models, preferring the session's provider.
// expandPaths resolves agent-declared extension paths against the child's
// working directory, so an agent file can point at a sibling directory.
func expandPaths(paths []string, cwd string) []string {
	out := make([]string, 0, len(paths))
	for _, path := range paths {
		if !filepath.IsAbs(path) && !strings.HasPrefix(path, "~") {
			path = filepath.Join(cwd, path)
		}
		out = append(out, path)
	}
	return out
}

func resolveModel(ctx sdk.Context, spec string) (any, error) {
	if spec == "" {
		return nil, nil
	}
	registry := ctx.ModelRegistry()
	if provider, id, ok := strings.Cut(spec, "/"); ok {
		if provider == "" || id == "" {
			return nil, fmt.Errorf("agent model %q is incomplete", spec)
		}
		model, err := registry.Find(provider, id)
		if err != nil {
			return nil, fmt.Errorf("resolve model %q: %w", spec, err)
		}
		if model == nil {
			return nil, fmt.Errorf("model %q is not available", spec)
		}
		return model, nil
	}
	available, err := registry.GetAvailable()
	if err != nil {
		return nil, fmt.Errorf("resolve model %q: %w", spec, err)
	}
	var fallback map[string]any
	for _, model := range available {
		id, _ := model["id"].(string)
		if !strings.EqualFold(id, spec) {
			continue
		}
		if provider, _ := model["provider"].(string); provider == ctx.ModelProvider() {
			return model, nil
		}
		if fallback == nil {
			fallback = model
		}
	}
	if fallback != nil {
		return fallback, nil
	}
	return nil, fmt.Errorf("model %q is not available", spec)
}

// lastAssistantTextFromMessages is the fallback when the state carried no last
// assistant text, for example after a run that ended on a tool call.
func lastAssistantTextFromMessages(session *sdk.AgentSession) string {
	messages, err := session.Messages()
	if err != nil {
		return ""
	}
	for i := len(messages) - 1; i >= 0; i-- {
		message := messages[i]
		if message["role"] != "assistant" {
			continue
		}
		if text := textOf(message["content"]); text != "" {
			return text
		}
	}
	return ""
}

func textOf(content any) string {
	blocks, ok := content.([]any)
	if !ok {
		text, _ := content.(string)
		return strings.TrimSpace(text)
	}
	var parts []string
	for _, raw := range blocks {
		block, ok := raw.(map[string]any)
		if !ok || block["type"] != "text" {
			continue
		}
		if text, ok := block["text"].(string); ok && text != "" {
			parts = append(parts, text)
		}
	}
	return strings.TrimSpace(strings.Join(parts, "\n"))
}

func formatResult(role string, id int, took time.Duration, summary string, toolCalls int, reused bool) string {
	if summary == "" {
		summary = "(the subagent returned no text)"
	}
	head := fmt.Sprintf("%s #%d · %s · %d tool call(s)", role, id, took.Round(100*time.Millisecond), toolCalls)
	if reused {
		head += " · warm session"
	}
	return head + "\n\n" + truncateForParent(summary, id)
}

// truncateForParent keeps the parent's context budget: the first
// maxResultChars of the summary reach the model, and the rest stays in the
// run log.
func truncateForParent(summary string, id int) string {
	if len(summary) <= maxResultChars {
		return summary
	}
	cut := maxResultChars
	for cut > 0 && !utf8.RuneStart(summary[cut]) {
		cut--
	}
	return summary[:cut] + fmt.Sprintf("\n\n[摘要已截断：共 %d 字符。完整内容用 /subagents 或 alt+a 查看 #%d，按 Enter 粘贴。]", len(summary), id)
}
