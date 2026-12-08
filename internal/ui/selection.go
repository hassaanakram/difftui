package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/hassaanakram/difftui/internal/agent"
	"github.com/hassaanakram/difftui/internal/clip"
	"github.com/hassaanakram/difftui/internal/git"
)

// selection is the span of diff lines under the cursor (or under the visual
// selection), snapshotted so it survives the comment prompt.
type selection struct {
	path  string
	lines []git.Line
	// elided is true when the span crosses a collapsed run of unchanged lines,
	// which makes the line range non-contiguous.
	elided bool
}

// sentMsg reports the outcome of a background send to the agent.
type sentMsg struct{ text string }

// selRange is the inclusive display-line span the cursor covers: one line
// normally, anchor..cursor in visual mode.
func (m *model) selRange() (lo, hi int) {
	lo, hi = m.dcur, m.dcur
	if m.visual {
		lo, hi = min(m.dcur, m.vAnchor), max(m.dcur, m.vAnchor)
	}
	return max(lo, 0), min(hi, len(m.display)-1)
}

// gather snapshots the current selection, or nil when nothing is selected.
func (m *model) gather() *selection {
	fv := m.current()
	if fv == nil || fv.diff == nil || len(m.display) == 0 {
		return nil
	}
	lo, hi := m.selRange()
	sel := &selection{path: m.files[m.selFile].Path}
	for i := lo; i <= hi; i++ {
		d := m.display[i]
		if d.idx < 0 { // a "⋯ N unchanged lines ⋯" marker
			if len(sel.lines) > 0 {
				sel.elided = true
			}
			continue
		}
		sel.lines = append(sel.lines, fv.diff.Lines[d.idx])
	}
	if len(sel.lines) == 0 {
		return nil
	}
	return sel
}

// lineNo is the line's number on whichever side it exists.
func lineNo(l git.Line) int {
	if l.NewNo > 0 {
		return l.NewNo
	}
	return l.OldNo
}

// ref is the "path:start-end" reference for the span, the form an agent can
// open directly.
func (s *selection) ref() string {
	first, last := lineNo(s.lines[0]), lineNo(s.lines[len(s.lines)-1])
	if first == last {
		return fmt.Sprintf("%s:%d", s.path, first)
	}
	return fmt.Sprintf("%s:%d-%d", s.path, first, last)
}

// plain is the selected text as it would appear in the file: markers and line
// numbers stripped, and removed lines left out — they are not in the file any
// more, so pasting them back would be wrong. A selection of nothing but
// removals keeps them, since dropping everything is never what was meant.
func (s *selection) plain() (text string, skipped int) {
	var keep []git.Line
	for _, l := range s.lines {
		if l.Kind == git.Removed {
			skipped++
			continue
		}
		keep = append(keep, l)
	}
	if len(keep) == 0 {
		keep, skipped = s.lines, 0
	}
	var b strings.Builder
	for i, l := range keep {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(l.Text)
	}
	return b.String(), skipped
}

// block is the selection as a fenced diff, keeping the +/- markers so the
// reader sees what changed and not just the result.
func (s *selection) block() string {
	var b strings.Builder
	b.WriteString(s.ref())
	if s.elided {
		b.WriteString(" (unchanged lines elided)")
	}
	b.WriteString("\n```diff\n")
	for _, l := range s.lines {
		switch l.Kind {
		case git.Added:
			b.WriteByte('+')
		case git.Removed:
			b.WriteByte('-')
		default:
			b.WriteByte(' ')
		}
		b.WriteString(l.Text)
		b.WriteByte('\n')
	}
	b.WriteString("```")
	return b.String()
}

// ---- actions ------------------------------------------------------------

// yank copies the selection. withDiff keeps the +/- markers and the file
// reference; otherwise it's the bare text, ready to paste into a prompt.
func (m *model) yank(withDiff bool) {
	sel := m.gather()
	if sel == nil {
		m.message = "nothing to copy"
		return
	}
	var text, what string
	if withDiff {
		text, what = sel.block(), "diff block"
	} else {
		plain, skipped := sel.plain()
		text, what = plain, fmt.Sprintf("%d line%s", len(sel.lines), plural(len(sel.lines)))
		if skipped > 0 {
			what += fmt.Sprintf(" (%d removed skipped)", skipped)
		}
	}
	where, err := clip.Copy(text)
	if err != nil {
		m.message = "copy failed: " + err.Error()
	} else {
		m.message = fmt.Sprintf("copied %s to %s", what, where)
	}
	m.visual = false
}

// startComment opens the comment prompt over the current selection. The
// selection is frozen now so the prompt can't be invalidated by a stray key.
func (m *model) startComment() {
	sel := m.gather()
	if sel == nil {
		m.message = "nothing to comment on"
		return
	}
	target, err := agent.Find(m.repo.Root)
	if err != nil {
		m.message = "no agent to send to: " + err.Error()
		return
	}
	m.pending, m.target = sel, target
	m.commenting = true
	m.comment.SetValue("")
	m.comment.Focus()
}

// sendComment delivers the comment and its diff block to the agent's prompt.
func (m *model) sendComment(text string) tea.Cmd {
	sel, target := m.pending, m.target
	m.pending, m.target = nil, nil
	m.visual = false
	if sel == nil || target == nil {
		return nil
	}
	text = strings.TrimSpace(text)
	if text == "" {
		m.message = "comment cancelled (empty)"
		return nil
	}
	body := text + "\n\n" + sel.block()
	label := target.Label()
	m.message = "sending to " + label + "…"
	return func() tea.Msg {
		if err := target.Send(body); err != nil {
			return sentMsg{"send failed: " + err.Error()}
		}
		return sentMsg{"sent " + sel.ref() + " to " + label}
	}
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// yankPath copies the path of the file under the list cursor — the quickest
// way to point an agent at a whole file rather than a span of it.
func (m *model) yankPath() {
	if m.cursor >= len(m.rows) || m.rows[m.cursor].isHeader() {
		m.message = "no file selected"
		return
	}
	path := m.files[m.rows[m.cursor].file].Path
	where, err := clip.Copy(path)
	if err != nil {
		m.message = "copy failed: " + err.Error()
		return
	}
	m.message = "copied " + path + " to " + where
}
