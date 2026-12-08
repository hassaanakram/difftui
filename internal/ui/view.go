package ui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/hassaanakram/difftui/internal/git"
	"github.com/mattn/go-runewidth"
)

func displayWidth(s string) int { return runewidth.StringWidth(s) }

func padRight(s string, w int) string {
	if d := w - lipgloss.Width(s); d > 0 {
		return s + strings.Repeat(" ", d)
	}
	return s
}

func (m *model) View() string {
	if m.width == 0 || m.height == 0 {
		return ""
	}
	lw := m.leftWidth()
	rw := max(1, m.width-lw-1)
	h := m.bodyHeight()

	left := m.renderList(lw, h)
	var right []string
	if m.showHelp {
		right = m.renderHelp(rw, h)
	} else {
		right = m.renderDiff(rw, h)
	}
	sepStyle := styles.sep
	if m.focus == focusDiff {
		sepStyle = styles.sepFocus
	}
	sep := sepStyle.Render("│")

	var b strings.Builder
	b.WriteString(m.renderHeader())
	b.WriteByte('\n')
	for i := 0; i < h; i++ {
		b.WriteString(padRight(left[i], lw))
		b.WriteString(sep)
		b.WriteString(right[i])
		b.WriteByte('\n')
	}
	b.WriteString(m.renderStatus())
	return b.String()
}

func (m *model) renderHeader() string {
	var parts []string
	for i, name := range []string{"base", "commits", "push", "uncommitted"} {
		label := fmt.Sprintf("%d %s", i+1, name)
		if git.Mode(i) == git.ModeCommits {
			label = fmt.Sprintf("%d commits:%d", i+1, max(m.cfg.Commits, 1))
		}
		if git.Mode(i) == m.mode {
			parts = append(parts, styles.headerModeActive.Render(label))
		} else {
			parts = append(parts, styles.headerMode.Render(label))
		}
	}
	tabs := strings.Join(parts, "")
	var desc string
	if m.specErr != nil {
		desc = "error"
	} else {
		var add, del int
		for _, f := range m.files {
			add += f.Added
			del += f.Deleted
		}
		desc = fmt.Sprintf("%s · %d files ", m.spec.Description, len(m.files)) +
			styles.addNum.Background(lipgloss.Color(bgBar)).Render(fmt.Sprintf("+%d", add)) +
			styles.header.Render(" ") +
			styles.delNum.Background(lipgloss.Color(bgBar)).Render(fmt.Sprintf("-%d", del))
	}
	line := tabs + styles.header.Render("  ") + styles.header.Render(desc)
	if lipgloss.Width(line) > m.width {
		line = truncateANSI(line, m.width)
	}
	return line + styles.header.Render(strings.Repeat(" ", max(0, m.width-lipgloss.Width(line))))
}

func (m *model) renderStatus() string {
	if m.searching {
		m.input.Width = m.width - 3
		return padRight(m.input.View(), m.width)
	}
	if m.commenting {
		ref := m.pendingRef()
		// 10 for the prompt, 4 for the separator, 1 for the input's own cursor.
		m.comment.Width = max(1, m.width-15-lipgloss.Width(ref))
		line := m.comment.View() + styles.dim.Render("  → "+ref)
		return padRight(truncateANSI(line, m.width), m.width)
	}
	left := styles.bar.Render(" ")
	if m.visual {
		lo, hi := m.selRange()
		left = styles.barVisual.Render(fmt.Sprintf(" VISUAL %d ", hi-lo+1))
	}
	if m.selFile >= 0 && m.selFile < len(m.files) {
		left += styles.bar.Bold(true).Render(m.files[m.selFile].Path)
	}
	view := "hunks"
	if m.cfg.FullFile {
		view = "full"
	}
	left += styles.bar.Render("  [" + view + "]")
	if m.re != nil {
		var info string
		switch {
		case m.totalMatches == 0:
			info = "no matches"
		default:
			files := "files"
			if m.matchFiles == 1 {
				files = "file"
			}
			cur := "-"
			if g := m.globalMatchIndex(); g > 0 {
				cur = fmt.Sprint(g)
			}
			info = fmt.Sprintf("%s of %d in %d %s", cur, m.totalMatches, m.matchFiles, files)
		}
		left += styles.bar.Render(fmt.Sprintf("  /%s  (%s)", m.query, info))
	}
	if m.message != "" {
		left += styles.bar.Render("  — " + m.message)
	}
	right := styles.barKey.Render("?") + styles.bar.Render(" help  ") +
		styles.barKey.Render("v") + styles.bar.Render(" select  ") +
		styles.barKey.Render("y") + styles.bar.Render(" copy  ") +
		styles.barKey.Render("C") + styles.bar.Render(" comment  ") +
		styles.barKey.Render("/") + styles.bar.Render(" search ")
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		left = truncateANSI(left, m.width)
		return left + styles.bar.Render(strings.Repeat(" ", max(0, m.width-lipgloss.Width(left))))
	}
	return left + styles.bar.Render(strings.Repeat(" ", gap)) + right
}

// pendingRef labels what the open comment prompt is about.
func (m *model) pendingRef() string {
	if m.pending == nil {
		return ""
	}
	ref := m.pending.ref()
	if m.target != nil {
		ref += " · " + m.target.Label()
	}
	return ref
}

func truncateANSI(s string, w int) string {
	return lipgloss.NewStyle().MaxWidth(w).Render(s)
}

func (m *model) renderList(w, h int) []string {
	out := make([]string, h)
	if m.specErr != nil {
		msg := runewidth.Truncate(" (no files)", w, "…")
		out[0] = styles.dim.Render(msg)
		return out
	}
	if len(m.rows) == 0 {
		out[0] = styles.dim.Render(runewidth.Truncate(" no changes", w, "…"))
		return out
	}
	for i := 0; i < h; i++ {
		r := m.listOff + i
		if r >= len(m.rows) {
			break
		}
		out[i] = m.renderListRow(m.rows[r], w, r == m.cursor)
	}
	return out
}

func (m *model) gutterNumWidth(fv *fileView) int {
	maxN := 0
	if fv != nil && fv.diff != nil && len(fv.diff.Lines) > 0 {
		l := fv.diff.Lines[len(fv.diff.Lines)-1]
		maxN = max(l.OldNo, l.NewNo)
		for _, ln := range fv.diff.Lines {
			maxN = max(maxN, ln.OldNo, ln.NewNo)
		}
	}
	return max(3, len(strconv.Itoa(maxN)))
}

// contentWidth is the width available for code in the diff pane.
func (m *model) contentWidth(fv *fileView) int {
	rw := max(1, m.width-m.leftWidth()-1)
	return max(1, rw-(2*m.gutterNumWidth(fv)+3))
}

func centerMsg(lines []string, w int, msg string, st lipgloss.Style) {
	if len(lines) == 0 {
		return
	}
	msg = runewidth.Truncate(msg, w-2, "…")
	lines[min(2, len(lines)-1)] = "  " + st.Render(msg)
}

func (m *model) renderDiff(w, h int) []string {
	out := make([]string, h)
	if m.specErr != nil {
		centerMsg(out, w, m.specErr.Error(), styles.errText)
		return out
	}
	fv := m.current()
	if fv == nil {
		if len(m.files) == 0 {
			centerMsg(out, w, "No differences.", styles.dim)
		}
		return out
	}
	switch {
	case fv.err != nil:
		centerMsg(out, w, fv.err.Error(), styles.errText)
		return out
	case fv.diff.Binary:
		centerMsg(out, w, "Binary file differs.", styles.dim)
		return out
	case len(m.display) == 0:
		msg := "No textual changes."
		if f := m.files[m.selFile]; f.OldPath != "" && !fv.diff.HasChanges() {
			msg = "Renamed from " + f.OldPath + " (content unchanged)."
		} else if fv.diff.HasChanges() {
			msg = "No changes within the current view."
		}
		if fv.diff.Note != "" {
			msg += " (" + fv.diff.Note + ")"
		}
		centerMsg(out, w, msg, styles.dim)
		return out
	}

	numW := m.gutterNumWidth(fv)
	cw := max(1, w-(2*numW+3))

	// Matches by display line.
	byLine := map[int][]int{}
	for i, mt := range m.matches {
		if mt.line >= m.yOff && mt.line < m.yOff+h {
			byLine[mt.line] = append(byLine[mt.line], i)
		}
	}
	selLo, selHi := m.selRange()
	showCursor := m.focus == focusDiff || m.visual

	for i := 0; i < h; i++ {
		di := m.yOff + i
		if di >= len(m.display) {
			break
		}
		d := m.display[di]
		if d.idx < 0 {
			s := "unchanged line"
			if d.gap != 1 {
				s += "s"
			}
			label := fmt.Sprintf(" ⋯ %d %s ⋯ ", d.gap, s)
			lw := runewidth.StringWidth(label)
			left := max(0, (w-lw)/2)
			right := max(0, w-lw-left)
			out[i] = styles.sep.Render(strings.Repeat("─", left)) + styles.gap.Render(label) +
				styles.sep.Render(strings.Repeat("─", right))
			continue
		}
		mark := lineMark{
			selected: m.visual && di >= selLo && di <= selHi,
			cursor:   showCursor && di == m.dcur,
		}
		out[i] = m.renderCodeLine(fv, d.idx, numW, cw, byLine[di], mark)
	}
	return out
}

// lineMark says how a diff line stands relative to the cursor and the visual
// selection.
type lineMark struct {
	selected bool
	cursor   bool
}

func (m *model) renderCodeLine(fv *fileView, idx, numW, cw int, matchIdx []int, mark lineMark) string {
	l := fv.diff.Lines[idx]
	kind := 0
	bg := bgNone
	switch l.Kind {
	case git.Added:
		kind, bg = 1, bgKindAdd
	case git.Removed:
		kind, bg = 2, bgKindDel
	}
	gutterStyle := styles.gutter[kind]
	if mark.selected {
		bg = selBg(bg)
		gutterStyle = styles.gutterSel[kind]
	} else if mark.cursor {
		gutterStyle = styles.gutterCur
	}
	num := func(n int) string {
		if n == 0 {
			return strings.Repeat(" ", numW)
		}
		return fmt.Sprintf("%*d", numW, n)
	}
	gutter := gutterStyle.Render(" " + num(l.OldNo) + " " + num(l.NewNo) + " ")

	// Per-byte match state: 0 none, 1 match, 2 current match.
	text := fv.texts[idx]
	var mstate []byte
	if len(matchIdx) > 0 {
		mstate = make([]byte, len(text))
		for _, mi := range matchIdx {
			mt := m.matches[mi]
			v := byte(1)
			if mi == m.curMatch {
				v = 2
			}
			for p := mt.start; p < mt.end && p < len(text); p++ {
				mstate[p] = v
			}
		}
	}

	var b strings.Builder
	col := 0
	pos := 0 // byte position in text
	end := m.xOff + cw
	var run strings.Builder
	runKey := codeStyleKey{bg: -1}
	flush := func() {
		if run.Len() > 0 {
			b.WriteString(m.code.get(runKey.tok, runKey.bg).Render(run.String()))
			run.Reset()
		}
	}
	emit := func(k codeStyleKey, s string) {
		if k != runKey {
			flush()
			runKey = k
		}
		run.WriteString(s)
	}
outer:
	for _, sp := range fv.spans[idx] {
		for _, r := range sp.Text {
			rl := len(string(r))
			rwid := runewidth.RuneWidth(r)
			k := codeStyleKey{tok: sp.Token, bg: bg}
			if mstate != nil && pos < len(mstate) && mstate[pos] > 0 {
				k.bg = bgKindMatch
				if mstate[pos] == 2 {
					k.bg = bgKindCurMatch
				}
			}
			pos += rl
			if col+rwid <= m.xOff {
				col += rwid
				continue
			}
			if col+rwid > end {
				break outer
			}
			if col < m.xOff { // wide rune straddling the left edge
				emit(k, strings.Repeat(" ", col+rwid-m.xOff))
			} else {
				emit(k, string(r))
			}
			col += rwid
		}
	}
	flush()
	used := max(0, col-m.xOff)
	if used < cw {
		b.WriteString(m.code.get(0, bg).Render(strings.Repeat(" ", cw-used)))
	}
	return gutter + b.String()
}

var helpLines = [][2]string{
	{"", "Navigation"},
	{"tab", "switch focus between file list and diff"},
	{"j/k ↑/↓", "move in list / scroll diff"},
	{"]/[  J/K", "next / previous file"},
	{"}/{", "next / previous change block"},
	{"ctrl+d/u", "half page down / up"},
	{"space ctrl+f/b", "page down / up"},
	{"g/G", "top / bottom"},
	{"h/l ←/→", "scroll horizontally (diff); 0 resets"},
	{"enter/z", "collapse / expand folder group"},
	{"</>", "shrink / grow file list"},
	{"", ""},
	{"", "View"},
	{"f", "toggle full file / hunks only"},
	{"c", "cycle hunk context lines (0,3,6,9)"},
	{"1", "diff against base branch (merge-base → working tree)"},
	{"2", "diff of last N commits"},
	{"+/-", "increase / decrease N commits"},
	{"3", "what you'd push: upstream → working tree"},
	{"4", "uncommitted changes (HEAD → working tree)"},
	{"m", "switch to next mode (base → commits → push → uncommitted)"},
	{"r", "refresh"},
	{"", ""},
	{"", "Select & share (diff pane)"},
	{"v", "start / drop a line selection (or drag with the mouse)"},
	{"y", "copy the selection as plain text (file path, in the list)"},
	{"Y", "copy it as a diff block with its file:line reference"},
	{"C", "comment on it and send that to this session's agent"},
	{"", ""},
	{"", "Search"},
	{"/", "search (smart-case, literal)"},
	{"n / p (N)", "next / previous match across all files"},
	{"esc", "clear search"},
	{"", ""},
	{"q", "quit"},
}

func (m *model) renderHelp(w, h int) []string {
	out := make([]string, h)
	for i, hl := range helpLines {
		if i+1 >= h {
			break
		}
		var s string
		switch {
		case hl[0] == "" && hl[1] != "":
			s = "  " + styles.listDir.Render(hl[1])
		case hl[0] != "":
			s = "  " + styles.helpKey.Render(fmt.Sprintf("%-16s", hl[0])) + styles.helpText.Render(hl[1])
		}
		out[i+1] = truncateANSI(s, w)
	}
	return out
}
