package subagent

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	sdk "github.com/MichaelKinsy/PiG/extensions/sdk"
)

// The host exits on a rendered line wider than the terminal, so every line a
// component sends must fit the width it was rendered at.
func TestRenderFitsWidth(t *testing.T) {
	reg := newRegistry()
	long := strings.Repeat("很长的一行中文摘要，带 emoji 🐷 和 a-very-long-path/without/any/spaces/that/must/break/at/cell/boundaries ", 40)
	r := reg.start("reviewer", "检查 "+long, "/tmp/work", "test")
	reg.update(r.ID, func(r *run) {
		r.Summary = "\x1b[31m红色的失败\x1b[0m\n\t第二行带制表符 " + long
		r.State = stateDone
		r.Ended = time.Now()
	})

	for width := 4; width <= 120; width += 7 {
		d := &dialog{reg: reg, height: 30}
		for _, line := range d.Render(width) {
			if got := cellWidth(line); got > width {
				t.Fatalf("width %d: line is %d cells: %q", width, got, line)
			}
		}
	}
}

func TestWrapCells(t *testing.T) {
	cases := []struct {
		name  string
		text  string
		width int
	}{
		{"cjk", "这是一段没有空格的中文，需要按单元格切分才能放进窄窗口里。", 12},
		{"path", "/a/very/long/path/that/is/wider/than/the/pane", 10},
		{"tabs", "a\tb\tc", 4},
		{"ansi", "\x1b[1mbold\x1b[0m and plain", 8},
		{"newlines", "one\n\ntwo", 6},
	}
	for _, tc := range cases {
		for _, line := range wrapCells(tc.text, tc.width) {
			if got := cellWidth(line); got > tc.width {
				t.Errorf("%s: %q is %d cells, want <= %d", tc.name, line, got, tc.width)
			}
		}
	}
}

func TestDialogKeys(t *testing.T) {
	reg := newRegistry()
	first := reg.start("scout", "first", "/tmp", "test")
	reg.update(first.ID, func(r *run) { r.State = stateDone; r.Summary = "first summary" })
	second := reg.start("reviewer", "second", "/tmp", "test")
	reg.update(second.ID, func(r *run) { r.State = stateDone; r.Summary = "second summary" })

	d := &dialog{reg: reg, height: 24}
	// Newest first: up/down moves and Enter returns the selected summary.
	if _, err := d.HandleInput("j"); err != nil {
		t.Fatal(err)
	}
	result, err := d.HandleInput("\r")
	if err != nil {
		t.Fatal(err)
	}
	if !result.Done {
		t.Fatal("Enter should close the dialog")
	}
	value, ok := result.Value.(map[string]any)
	if !ok {
		t.Fatalf("Enter should return a value, got %T", result.Value)
	}
	if value["summary"] != "first summary" {
		t.Fatalf("selected summary = %v, want the older run", value["summary"])
	}

	d = &dialog{reg: reg, height: 24}
	result, _ = d.HandleInput("q")
	if !result.Done {
		t.Fatal("q should close the dialog")
	}

	// The shortcut that opens the window also closes it, and every other
	// closing key works.
	for _, key := range []string{"\x1b", "Q", "\x03", "\x1ba", "\x04"} {
		d := &dialog{reg: reg, height: 24}
		result, err := d.HandleInput(key)
		if err != nil {
			t.Fatalf("%q: %v", key, err)
		}
		if !result.Done {
			t.Fatalf("%q should close the dialog", key)
		}
	}
}

func TestParseAgentFile(t *testing.T) {
	content := `---
name: reviewer
description: "Review code, read-only"
tools: [read, bash]
model: deepseek-flash
thinking: low
---

You review.
Second line.
`
	a, ok := parseAgentFile(content)
	if !ok {
		t.Fatal("file should parse")
	}
	if a.Name != "reviewer" || a.Description != "Review code, read-only" {
		t.Fatalf("frontmatter = %+v", a)
	}
	if strings.Join(a.Tools, ",") != "read,bash" {
		t.Fatalf("tools = %v", a.Tools)
	}
	if a.Model != "deepseek-flash" || a.Thinking != "low" {
		t.Fatalf("model/thinking = %q/%q", a.Model, a.Thinking)
	}
	if a.Prompt != "You review.\nSecond line." {
		t.Fatalf("prompt = %q", a.Prompt)
	}

	if _, ok := parseAgentFile("no frontmatter"); ok {
		t.Fatal("a file without frontmatter must not parse")
	}
	if _, ok := parseAgentFile("---\nname: x\n---\nbody"); ok {
		t.Fatal("a file without a description must not parse")
	}
}

func TestLoadAgentDir(t *testing.T) {
	dir := t.TempDir()
	body := fmt.Sprintf("---\nname: alpha\ndescription: from-dir\ntools: read\n---\n\nprompt\n")
	if err := os.WriteFile(dir+"/alpha.md", []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	agents := loadAgentDir(dir)
	if len(agents) != 1 || agents[0].Description != "from-dir" {
		t.Fatalf("agents = %+v", agents)
	}
	if agents[0].Source != dir+"/alpha.md" {
		t.Fatalf("source = %q", agents[0].Source)
	}
}

func TestTruncateForParent(t *testing.T) {
	short := strings.Repeat("a", maxResultChars)
	if got := truncateForParent(short, 1); got != short {
		t.Fatalf("a summary at the budget must pass through, got %d bytes", len(got))
	}
	long := strings.Repeat("中文", maxResultChars/3)
	got := truncateForParent(long, 7)
	if !strings.HasPrefix(got, "中文") {
		t.Fatalf("truncated text must start with the summary: %q", got[:12])
	}
	if !utf8.ValidString(got) {
		t.Fatal("truncation must not split a rune")
	}
	if !strings.Contains(got, "#7") {
		t.Fatalf("the note must name the run: %q", got[len(got)-80:])
	}
}

// Guard the component interfaces the SDK relies on.
var (
	_ sdk.RemoteComponent            = (*dialog)(nil)
	_ sdk.RemoteComponentInvalidator = (*dialog)(nil)
	_ sdk.RemoteComponentDisposer    = (*dialog)(nil)
)
