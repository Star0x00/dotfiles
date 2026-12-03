package subagent

import (
	"os"
	"sync/atomic"

	sdk "github.com/MichaelKinsy/PiG/extensions/sdk"
)

// Extension registers the task tool, its subagent runs and the /subagents
// window that shows what each run returned.
func Extension() *sdk.Extension {
	e := sdk.New("subagent")
	runs := newRegistry()
	sessions := newPool()
	var open atomic.Bool

	// The tool description lists the agents found at startup. Validation
	// re-reads the agent files, so a new file works without /reload.
	cwd, _ := os.Getwd()
	configHome := defaultConfigHome()
	agents := discoverAgents(cwd, configHome)

	e.ToolWithGuidelines("task", describeTool(agents), taskSchema(),
		[]string{
			"Use task for work that would flood this session with file reads: research, review, test runs, architecture mapping. The subagent cannot see this conversation, so its prompt must be self-contained.",
			"Ask one question per task and name the paths or diff range you want looked at; then act on the answer here instead of asking the same thing again.",
		},
		func(ctx sdk.Context, params map[string]any) (any, error) {
			return task(ctx, runs, sessions, params)
		})

	e.Command("subagents", "Open the subagent log: pick a finished run and paste its summary into the editor.", func(ctx sdk.Context, args string) error {
		return openDialog(ctx, runs, sessions, &open, args)
	})

	// alt+<letter> survives every terminal: ctrl+shift+<letter> usually arrives
	// as plain ctrl+<letter>, and ctrl+a is the editor's line start.
	// The action name lets keybindings.json rebind it.
	e.ShortcutWithOptions("alt+a", sdk.ShortcutOptions{
		Description: "Open the subagent log",
		Action:      "subagents.open",
	}, func(ctx sdk.Context) error {
		return openDialog(ctx, runs, sessions, &open, "")
	})

	e.OnSessionShutdown(func(ctx sdk.Context, _ map[string]any) (any, error) {
		ctx.ClearStatus(statusKey)
		sessions.closeAll()
		return nil, nil
	})

	return e
}

// defaultConfigHome mirrors the host's config root for the tool description,
// which is built before a Context exists. A handler re-reads the real one.
func defaultConfigHome() string {
	if home := os.Getenv("PIG_HOME"); home != "" {
		return home
	}
	if dir, err := os.UserConfigDir(); err == nil {
		return dir + "/pig"
	}
	return ""
}

func taskSchema() sdk.Schema {
	return sdk.Schema{
		"type": "object",
		"properties": map[string]any{
			"agent": map[string]any{
				"type":        "string",
				"description": "Which agent runs the task: a name from the Agents list in this tool's description.",
			},
			"prompt": map[string]any{
				"type":        "string",
				"description": "The whole task, self-contained. The subagent sees nothing else.",
			},
			"cwd": map[string]any{
				"type":        "string",
				"description": "Working directory for the child session. Defaults to this session's directory.",
			},
		},
		"required": []string{"agent", "prompt"},
	}
}
