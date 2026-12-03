package subagent

import (
	"fmt"
	"strings"
	"sync"
	"time"

	sdk "github.com/MichaelKinsy/PiG/extensions/sdk"
)

const (
	// reuseIdle is how long a warm child session is kept after its last run.
	reuseIdle = 20 * time.Minute
	// reuseMaxPercent and reuseMaxTokens close a warm session once it is
	// either half full or this large. A percentage alone is not a budget on a
	// million-token window.
	reuseMaxPercent = 50.0
	reuseMaxTokens  = 60_000
)

// warm is one reusable child session. The registry keeps at most one per key
// (agent and working directory), and only while it is idle.
type warm struct {
	fingerprint string
	session     *sdk.AgentSession
	lastUsed    time.Time
}

// pool holds warm child sessions for agents that ask for reuse. A fresh
// session per task is the default: it keeps the agent's context clean. Reuse
// is opt-in per agent file, and it trades that cleanliness for a cached
// transcript prefix on follow-up tasks.
type pool struct {
	mu   sync.Mutex
	warm map[string]*warm
}

func newPool() *pool { return &pool{warm: map[string]*warm{}} }

// fingerprint identifies the resolved configuration a warm session was built
// with, so an edited agent file never reuses a stale session.
func fingerprint(a agent, cwd string) string {
	return strings.Join([]string{
		a.Name,
		a.Model,
		a.Thinking,
		strings.Join(a.Tools, ","),
		strings.Join(a.Extensions, ","),
		a.Source,
		cwd,
	}, "\x00")
}

// take removes and returns the warm session for key, or nil when there is
// none, it no longer matches fingerprint, or it is not worth keeping.
func (p *pool) take(key, fp string) *sdk.AgentSession {
	p.mu.Lock()
	w, ok := p.warm[key]
	delete(p.warm, key)
	p.mu.Unlock()
	if !ok {
		return nil
	}
	if w.fingerprint != fp || time.Since(w.lastUsed) > reuseIdle || !usable(w.session) {
		w.session.Dispose()
		return nil
	}
	return w.session
}

// put stores session for the next task, or closes it when it should not be
// reused. The session is idle at this point: its run has finished.
func (p *pool) put(key, fp string, session *sdk.AgentSession) {
	if session == nil {
		return
	}
	if !usable(session) {
		session.Dispose()
		return
	}
	p.mu.Lock()
	if old, ok := p.warm[key]; ok && old.session != session {
		old.session.Dispose()
	}
	p.warm[key] = &warm{fingerprint: fp, session: session, lastUsed: time.Now()}
	p.mu.Unlock()
}

// sweep closes the sessions that outlived reuseIdle.
func (p *pool) sweep() {
	p.mu.Lock()
	var dead []*sdk.AgentSession
	for key, w := range p.warm {
		if time.Since(w.lastUsed) > reuseIdle {
			dead = append(dead, w.session)
			delete(p.warm, key)
		}
	}
	p.mu.Unlock()
	for _, session := range dead {
		session.Dispose()
	}
}

// closeAll closes every warm session and reports how many it closed.
func (p *pool) closeAll() int {
	p.mu.Lock()
	dead := make([]*sdk.AgentSession, 0, len(p.warm))
	for key, w := range p.warm {
		dead = append(dead, w.session)
		delete(p.warm, key)
	}
	p.mu.Unlock()
	for _, session := range dead {
		session.Dispose()
	}
	return len(dead)
}

// usable reports whether a session can take another task: it must be idle and
// still below reuseMaxPercent of its context window.
func usable(session *sdk.AgentSession) bool {
	if session == nil {
		return false
	}
	idle, err := session.IsIdle()
	if err != nil || !idle {
		return false
	}
	usage, err := session.GetContextUsage()
	if err != nil || usage == nil {
		return true
	}
	return usage.PercentOr(0) <= reuseMaxPercent && usage.TokensOr(0) <= reuseMaxTokens
}

// statsLine is the token and cache summary the window shows for a run.
func statsLine(stats *sdk.SessionStats) string {
	if stats == nil {
		return ""
	}
	tokens := stats.Tokens
	parts := []string{fmt.Sprintf("累计 in %s / out %s", shortTokens(tokens.Input), shortTokens(tokens.Output))}
	if tokens.CacheRead > 0 && tokens.Input+tokens.CacheRead > 0 {
		share := float64(tokens.CacheRead) / float64(tokens.Input+tokens.CacheRead) * 100
		parts = append(parts, fmt.Sprintf("缓存读 %s (%s)", shortTokens(tokens.CacheRead), shortPercent(share)))
	}
	if stats.ContextUsage != nil {
		parts = append(parts, fmt.Sprintf("上下文 %s (%s)", shortTokens(stats.ContextUsage.TokensOr(0)), shortPercent(stats.ContextUsage.PercentOr(0))))
	}
	return strings.Join(parts, " · ")
}

func shortPercent(percent float64) string {
	if percent >= 10 {
		return fmt.Sprintf("%.0f%%", percent)
	}
	return fmt.Sprintf("%.1f%%", percent)
}

func shortTokens(n int) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000)
	case n >= 1_000:
		return fmt.Sprintf("%.1fk", float64(n)/1_000)
	}
	return fmt.Sprintf("%d", n)
}
