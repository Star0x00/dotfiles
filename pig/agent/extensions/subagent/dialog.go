package subagent

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	sdk "github.com/MichaelKinsy/PiG/extensions/sdk"
)

// dialog is the floating window that shows subagent runs and their summaries.
// It draws its own frame because a RemoteComponent owns every row it sends.
type dialog struct {
	reg    *registry
	height int

	mu         sync.Mutex
	selectedID int
	scroll     int
	invalidate func()
}

// SetInvalidate implements sdk.RemoteComponentInvalidator.
func (d *dialog) SetInvalidate(fn func()) {
	d.mu.Lock()
	d.invalidate = fn
	d.mu.Unlock()
	debugf("dialog SetInvalidate(%v)", fn != nil)
}

// Dispose implements sdk.RemoteComponentDisposer.
func (d *dialog) Dispose() { debugf("dialog Dispose") }

func (d *dialog) changedExternally() {
	d.mu.Lock()
	fn := d.invalidate
	d.mu.Unlock()
	if fn != nil {
		fn()
	}
}

func (d *dialog) HandleInput(data string) (sdk.RemoteComponentResult, error) {
	runs := displayRuns(d.reg.snapshot())
	d.mu.Lock()
	defer d.mu.Unlock()
	debugf("dialog input %q runs=%d", data, len(runs))
	if len(runs) == 0 {
		switch data {
		case "\x1b", "q", "Q", "\x03", "\x04", "\x1ba", "\x1bA":
			return sdk.RemoteComponentResult{Done: true}, nil
		}
		return sdk.RemoteComponentResult{}, nil
	}
	index := indexOfRun(runs, d.selectedID)
	if index < 0 {
		index = 0
		d.selectedID = runs[0].ID
	}
	switch data {
	// Closing keys: q, Esc, Ctrl+C, Ctrl+D, Ctrl+Q, and the shortcut that
	// opened the window (alt+a) so it toggles.
	case "\x1b", "q", "Q", "\x03", "\x04", "\x11", "\x1ba", "\x1bA":
		return sdk.RemoteComponentResult{Done: true}, nil
	case "j", "\x1b[B", "\t":
		index = min(index+1, len(runs)-1)
		d.selectedID = runs[index].ID
		d.scroll = 0
	case "k", "\x1b[A":
		index = max(index-1, 0)
		d.selectedID = runs[index].ID
		d.scroll = 0
	case "g", "\x1b[H":
		d.scroll = 0
	case "G", "\x1b[F":
		d.scroll = 1 << 20
	case " ", "\x1b[6~":
		d.scroll += 8
	case "\x1b[5~", "b":
		d.scroll -= 8
		if d.scroll < 0 {
			d.scroll = 0
		}
	case "\r", "\n":
		r := runs[index]
		return sdk.RemoteComponentResult{Done: true, Value: map[string]any{
			"agent":   r.Role,
			"id":      strconv.Itoa(r.ID),
			"summary": r.Summary,
		}}, nil
	}
	return sdk.RemoteComponentResult{}, nil
}

func (d *dialog) Render(width int) []string {
	// The host exits on a line wider than the terminal, so a pane too narrow
	// for a frame degrades to one truncated label.
	if width < 12 {
		return []string{truncateCells("Subagents", width)}
	}
	inner := width - 4
	maxLines := 24
	if d.height > 0 {
		maxLines = max(d.height-2, 12)
	}
	runs := displayRuns(d.reg.snapshot())

	d.mu.Lock()
	if len(runs) > 0 && indexOfRun(runs, d.selectedID) < 0 {
		d.selectedID = runs[0].ID
	}
	selected := indexOfRun(runs, d.selectedID)
	scroll := d.scroll
	d.mu.Unlock()

	listRows := min(len(runs), 4)
	detailRows := max(maxLines-listRows-5, 3)

	out := make([]string, 0, listRows+detailRows+5)
	out = append(out, topBorder(width, "Subagents"))

	if len(runs) == 0 {
		out = append(out, frameRow(width, "还没有运行过子代理。让主会话调用 task 工具。"))
	} else {
		for i := 0; i < listRows; i++ {
			out = append(out, frameRow(width, runSummaryRow(runs[i], runs[i].ID == d.selectedID, inner)))
		}
	}
	out = append(out, separator(width))

	if selected < 0 {
		for i := 0; i < detailRows; i++ {
			out = append(out, frameRow(width, ""))
		}
	} else {
		detail := detailLines(runs[selected], inner)
		if scroll > len(detail)-detailRows {
			scroll = len(detail) - detailRows
		}
		scroll = max(scroll, 0)
		d.mu.Lock()
		d.scroll = scroll
		d.mu.Unlock()
		for i := 0; i < detailRows; i++ {
			line := ""
			if at := scroll + i; at < len(detail) {
				line = detail[at]
			}
			out = append(out, frameRow(width, line))
		}
		out = append(out, frameRow(width, footerLine(inner)))
	}
	out = append(out, bottomBorder(width))
	return out
}

// openDialog mounts the dialog as a floating overlay. An empty or numeric
// argument selects a run. Enter pastes the selected summary into the editor.
func openDialog(ctx sdk.Context, reg *registry, sessions *pool, open *atomic.Bool, args string) error {
	switch strings.ToLower(strings.TrimSpace(args)) {
	case "clear", "reset", "close":
		closed := sessions.closeAll()
		ctx.Notify(fmt.Sprintf("已关闭 %d 个温会话", closed), "info")
		return nil
	}
	if !ctx.HasUI() {
		return errors.New("/subagents needs the interactive terminal")
	}
	// A second open while one window is mounted would queue behind it and look
	// like a window that does not close. One window at a time.
	if !open.CompareAndSwap(false, true) {
		debugf("openDialog ignored: already open")
		ctx.Notify("子代理窗口已经打开了", "warn")
		return nil
	}
	defer open.Store(false)
	if len(reg.snapshot()) == 0 {
		ctx.Notify("还没有子代理运行记录", "warn")
		return nil
	}
	d := &dialog{reg: reg, height: ctx.Height()}
	if id, err := strconv.Atoi(strings.TrimSpace(args)); err == nil {
		d.selectedID = id
	}
	reg.setOnChange(d.changedExternally)
	debugf("openDialog runs=%d width=%d height=%d", len(reg.snapshot()), ctx.Width(), ctx.Height())
	value, err := ctx.Custom(d, sdk.RemoteOverlayOptions{
		Title:   "Subagents",
		Overlay: true,
		OverlayOptions: &sdk.OverlayOptions{
			Anchor:    "center",
			Width:     sdk.OverlayPercent(88),
			MaxHeight: sdk.OverlayPercent(82),
		},
	})
	reg.setOnChange(nil)
	debugf("openDialog returned value=%T err=%v", value, err)
	if err != nil {
		return err
	}
	answer, ok := value.(map[string]any)
	if !ok {
		return nil
	}
	summary, _ := answer["summary"].(string)
	if strings.TrimSpace(summary) == "" {
		ctx.Notify(fmt.Sprintf("子代理 %v 还没有返回摘要", answer["agent"]), "warn")
		return nil
	}
	ctx.PasteToEditor(summary)
	return nil
}

// displayRuns returns the newest run first.
func displayRuns(runs []run) []run {
	out := make([]run, len(runs))
	for i, r := range runs {
		out[len(runs)-1-i] = r
	}
	return out
}

func indexOfRun(runs []run, id int) int {
	if id == 0 {
		return -1
	}
	for i, r := range runs {
		if r.ID == id {
			return i
		}
	}
	return -1
}

func runSummaryRow(r run, selected bool, width int) string {
	mark := "  "
	if selected {
		mark = "› "
	}
	state := string(r.State)
	if r.State == stateRunning && r.LastTool != "" {
		state += ":" + r.LastTool
	}
	line := fmt.Sprintf("%s#%-2d %-9s %-18s %6s %3d calls  %s",
		mark, r.ID, r.Role, state, shortDuration(r.duration()), r.ToolCalls, firstLine(r.Prompt))
	return truncateCells(line, width)
}

func detailLines(r run, width int) []string {
	var lines []string
	head := fmt.Sprintf("%s #%d · %s · %s · %d 次工具调用",
		r.Role, r.ID, r.State, shortDuration(r.duration()), r.ToolCalls)
	if r.Reused {
		head += " · 温会话"
	}
	lines = append(lines, head)
	if r.Stats != "" {
		lines = append(lines, r.Stats)
	}
	if r.Source != "" && r.Source != "builtin" {
		lines = append(lines, "来源: "+r.Source)
	}
	if r.Cwd != "" {
		lines = append(lines, "cwd: "+r.Cwd)
	}
	if r.Err != "" {
		lines = append(lines, wrapCells("错误: "+r.Err, width)...)
	}
	lines = append(lines, "", "── 任务 ──")
	lines = append(lines, wrapCells(r.Prompt, width)...)
	lines = append(lines, "", "── 摘要 ──")
	switch {
	case r.Summary != "":
		lines = append(lines, wrapCells(r.Summary, width)...)
	case r.State == stateRunning:
		lines = append(lines, "（还在运行）")
	default:
		lines = append(lines, "（没有返回文本）")
	}
	return lines
}

func footerLine(inner int) string {
	return truncateCells("j/k 选择   Enter 粘贴摘要   q / Esc / alt+a 关闭", inner)
}

func topBorder(width int, title string) string {
	line := "┌─ " + truncateCells(title, max(width-8, 4)) + " "
	fill := width - cellWidth(line) - 1
	if fill < 0 {
		fill = 0
	}
	return line + strings.Repeat("─", fill) + "┐"
}

func separator(width int) string {
	return "├" + strings.Repeat("─", max(width-2, 0)) + "┤"
}

func bottomBorder(width int) string {
	return "└" + strings.Repeat("─", max(width-2, 0)) + "┘"
}

func frameRow(width int, text string) string {
	inner := width - 4
	return "│ " + padCells(truncateCells(text, inner), inner) + " │"
}

func shortDuration(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
}

func firstLine(s string) string {
	if at := strings.IndexByte(s, '\n'); at >= 0 {
		s = s[:at]
	}
	return strings.TrimSpace(s)
}

// wrapCells wraps text at width display cells. It breaks at spaces when it can
// and at cell boundaries when a word is wider than the pane, so a CJK sentence
// and a long path both fit.
func wrapCells(text string, width int) []string {
	if width < 1 {
		width = 1
	}
	var out []string
	for _, para := range strings.Split(sanitize(text), "\n") {
		para = strings.TrimSpace(para)
		if para == "" {
			out = append(out, "")
			continue
		}
		current := ""
		for _, word := range strings.Fields(para) {
			switch {
			case current == "" && cellWidth(word) <= width:
				current = word
			case current != "" && cellWidth(current)+1+cellWidth(word) <= width:
				current += " " + word
			default:
				if current != "" {
					out = append(out, current)
					current = ""
				}
				for cellWidth(word) > width {
					head, rest := splitCells(word, width)
					out = append(out, head)
					word = rest
				}
				current = word
			}
		}
		if current != "" {
			out = append(out, current)
		}
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

// sanitize expands tabs, drops control characters and removes ANSI escape
// sequences, so a summary cannot break the frame or move the cursor.
func sanitize(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	var b strings.Builder
	runes := []rune(text)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch {
		case r == 0x1b:
			// Skip the escape sequence that follows: CSI, OSC or a two-byte
			// escape. An unknown introducer is dropped alone.
			if i+1 >= len(runes) {
				continue
			}
			switch runes[i+1] {
			case '[':
				i += 2
				for i < len(runes) && (runes[i] < 0x40 || runes[i] > 0x7e) {
					i++
				}
			case ']':
				i += 2
				for i < len(runes) && runes[i] != 0x07 && !(runes[i] == 0x1b && i+1 < len(runes) && runes[i+1] == '\\') {
					i++
				}
				if i+1 < len(runes) && runes[i] == 0x1b && runes[i+1] == '\\' {
					i++
				}
			default:
				i++
			}
		case r == '\n':
			b.WriteRune(r)
		case r == '\t':
			b.WriteString("    ")
		case r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0):
			// skip
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func cellWidth(s string) int {
	width := 0
	for _, r := range s {
		width += runeWidth(r)
	}
	return width
}

func runeWidth(r rune) int {
	switch {
	case r == 0:
		return 0
	case r < 0x20 || r == 0x7f:
		return 0
	case unicode.Is(unicode.Mn, r), unicode.Is(unicode.Me, r), unicode.Is(unicode.Cf, r):
		return 0
	case isWide(r):
		return 2
	}
	return 1
}

func isWide(r rune) bool {
	switch {
	case r >= 0x1100 && r <= 0x115f,
		r >= 0x2e80 && r <= 0x303e,
		r >= 0x3041 && r <= 0x33ff,
		r >= 0x3400 && r <= 0x4dbf,
		r >= 0x4e00 && r <= 0x9fff,
		r >= 0xa000 && r <= 0xa4cf,
		r >= 0xac00 && r <= 0xd7a3,
		r >= 0xf900 && r <= 0xfaff,
		r >= 0xfe30 && r <= 0xfe4f,
		r >= 0xff00 && r <= 0xff60,
		r >= 0xffe0 && r <= 0xffe6,
		r >= 0x1f300 && r <= 0x1f64f,
		r >= 0x1f900 && r <= 0x1f9ff,
		r >= 0x20000 && r <= 0x3fffd:
		return true
	}
	return false
}

func truncateCells(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if cellWidth(s) <= width {
		return s
	}
	head, _ := splitCells(s, width-1)
	return head + "…"
}

func padCells(s string, width int) string {
	missing := width - cellWidth(s)
	if missing <= 0 {
		return s
	}
	return s + strings.Repeat(" ", missing)
}

func splitCells(s string, width int) (string, string) {
	if width <= 0 {
		return "", s
	}
	used := 0
	for i, r := range s {
		w := runeWidth(r)
		if used+w > width {
			return s[:i], s[i:]
		}
		used += w
	}
	return s, ""
}
