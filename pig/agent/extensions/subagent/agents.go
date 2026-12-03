package subagent

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// agent is one named subagent declaration: the fields of an agent file's
// frontmatter plus its body as the system prompt. This is the same shape a
// Piglet uses for a single agent, kept to the fields that a child session can
// apply.
type agent struct {
	Name        string
	Description string
	Prompt      string
	// Model is "provider/model" or a bare model id. Empty keeps PiG's default.
	Model string
	// Thinking is "", "low", "medium", "high" or "xhigh".
	Thinking string
	// Tools is the child session's tool allowlist. A child session has the
	// built-in tools only, so extension and MCP names here are dropped.
	Tools []string
	// Extensions are paths or names loaded into the child session, for a role
	// that needs a tool a child session does not have by default.
	Extensions []string
	// Reuse keeps the child session warm between tasks to the same agent and
	// directory, so a follow-up task starts from a cached transcript prefix
	// instead of a clean context. Off by default.
	Reuse bool
	// Source is the file the agent came from, or "builtin".
	Source string
}

// discoverAgents reads agent files from the sources below and returns them
// sorted by name. A later source overrides an earlier one with the same name.
//
//   - $PIG_SUBAGENT_AGENTS: extra directories, separated by the OS path list
//     separator. Highest precedence.
//   - .pig/agents in cwd or its nearest ancestor (project agents).
//   - <config home>/agent/agents (user agents).
//   - ~/.pi/agent/agents (read for compatibility with an existing Pi setup).
//
// When nothing is found, the built-in agents are returned so the tool still
// works on a fresh machine.
func discoverAgents(cwd, configHome string) []agent {
	found := map[string]agent{}
	order := agentDirs(cwd, configHome)
	for _, dir := range order {
		for _, a := range loadAgentDir(dir) {
			found[a.Name] = a
		}
	}
	agents := make([]agent, 0, len(found))
	for _, a := range found {
		agents = append(agents, a)
	}
	if len(agents) == 0 {
		return append([]agent(nil), builtinAgents...)
	}
	sort.Slice(agents, func(i, j int) bool { return agents[i].Name < agents[j].Name })
	return agents
}

func agentDirs(cwd, configHome string) []string {
	var dirs []string
	if extra := os.Getenv("PIG_SUBAGENT_AGENTS"); extra != "" {
		for _, dir := range filepath.SplitList(extra) {
			if dir = strings.TrimSpace(dir); dir != "" {
				dirs = append(dirs, dir)
			}
		}
	}
	if cwd != "" {
		if dir := nearestAgentDir(cwd); dir != "" {
			dirs = append(dirs, dir)
		}
	}
	if configHome != "" {
		dirs = append(dirs, filepath.Join(configHome, "agent", "agents"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".pi", "agent", "agents"))
	}
	return dirs
}

// nearestAgentDir walks up from dir looking for .pig/agents.
func nearestAgentDir(dir string) string {
	for {
		candidate := filepath.Join(dir, ".pig", "agents")
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

func loadAgentDir(dir string) []agent {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var agents []agent
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		content, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		a, ok := parseAgentFile(string(content))
		if !ok {
			continue
		}
		a.Source = path
		agents = append(agents, a)
	}
	return agents
}

// parseAgentFile reads the simple frontmatter agent files use:
//
//	---
//	name: reviewer
//	description: Code review specialist
//	tools: read, grep, find, ls, bash
//	model: deepseek-flash
//	thinking: low
//	extensions: [./web-search]
//	reuse: true
//	---
//	<prompt body>
//
// A file without a name or description is skipped.
func parseAgentFile(content string) (agent, bool) {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	if !strings.HasPrefix(content, "---\n") {
		return agent{}, false
	}
	rest := content[len("---\n"):]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return agent{}, false
	}
	frontmatter := rest[:end]
	body := rest[end+len("\n---"):]
	body = strings.TrimPrefix(body, "\n")

	var a agent
	for _, line := range strings.Split(frontmatter, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = unquote(strings.TrimSpace(value))
		switch key {
		case "name":
			a.Name = value
		case "description":
			a.Description = value
		case "model":
			a.Model = value
		case "thinking":
			a.Thinking = value
		case "tools":
			a.Tools = parseToolList(value)
		case "extensions":
			a.Extensions = parseToolList(value)
		case "reuse":
			a.Reuse = strings.EqualFold(value, "true") || strings.EqualFold(value, "yes")
		}
	}
	a.Prompt = strings.TrimSpace(body)
	if a.Name == "" || a.Description == "" || a.Prompt == "" {
		return agent{}, false
	}
	return a, true
}

// parseToolList accepts both spellings in use: "read, bash" and "[read, bash]".
func parseToolList(value string) []string {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "[") && strings.HasSuffix(value, "]") {
		value = strings.TrimSuffix(strings.TrimPrefix(value, "["), "]")
	}
	var tools []string
	for _, tool := range strings.Split(value, ",") {
		if tool = unquote(strings.TrimSpace(tool)); tool != "" {
			tools = append(tools, tool)
		}
	}
	return tools
}

func unquote(value string) string {
	if len(value) >= 2 {
		if (value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'') {
			return value[1 : len(value)-1]
		}
	}
	return value
}

func findAgent(agents []agent, name string) (agent, bool) {
	for _, a := range agents {
		if a.Name == name {
			return a, true
		}
	}
	return agent{}, false
}

func agentNames(agents []agent) []string {
	names := make([]string, 0, len(agents))
	for _, a := range agents {
		names = append(names, a.Name)
	}
	return names
}

func describeTool(agents []agent) string {
	var b strings.Builder
	b.WriteString("Run a subagent in a child session and return its final answer. ")
	b.WriteString("The subagent cannot see this conversation, so give it a self-contained prompt. ")
	b.WriteString("Use it for work that would flood this session with file reads.\n\nAgents:\n")
	for _, a := range agents {
		b.WriteString("- " + a.Name + ": " + a.Description + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}
