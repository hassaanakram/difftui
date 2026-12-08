package ui

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/hassaanakram/difftui/internal/git"
)

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.clampList()
		m.clampY()
		return m, nil
	case tea.MouseMsg:
		m.handleMouse(msg)
		return m, nil
	case sentMsg:
		m.message = msg.text
		return m, nil
	case tea.KeyMsg:
		if m.searching {
			return m.updateSearch(msg)
		}
		if m.commenting {
			return m.updateComment(msg)
		}
		// Rapidly typed keys can arrive batched as one multi-rune message.
		if msg.Type == tea.KeyRunes && len(msg.Runes) > 1 && !msg.Paste {
			var cmds []tea.Cmd
			for i, r := range msg.Runes {
				k := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}, Alt: msg.Alt}
				var cmd tea.Cmd
				if m.searching { // e.g. "/foo" typed fast
					m.input.SetValue(string(msg.Runes[i:]))
					m.input.CursorEnd()
					break
				}
				if m.commenting { // the rest of the burst belongs to the prompt
					m.comment.SetValue(string(msg.Runes[i:]))
					m.comment.CursorEnd()
					break
				}
				_, cmd = m.handleKey(k)
				cmds = append(cmds, cmd)
			}
			return m, tea.Batch(cmds...)
		}
		return m.handleKey(msg)
	}
	return m, nil
}

func (m *model) updateSearch(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEnter:
		m.searching = false
		m.input.Blur()
		m.startSearch(m.input.Value())
		return m, nil
	case tea.KeyEsc, tea.KeyCtrlC:
		m.searching = false
		m.input.Blur()
		return m, nil
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

// updateComment runs the comment prompt: enter sends, esc abandons.
func (m *model) updateComment(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEnter:
		m.commenting = false
		m.comment.Blur()
		return m, m.sendComment(m.comment.Value())
	case tea.KeyEsc, tea.KeyCtrlC:
		m.commenting = false
		m.comment.Blur()
		m.pending, m.target = nil, nil
		m.message = "comment cancelled"
		return m, nil
	}
	var cmd tea.Cmd
	m.comment, cmd = m.comment.Update(msg)
	return m, cmd
}

func (m *model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	m.message = ""
	key := msg.String()
	if m.showHelp {
		switch key {
		case "q", "ctrl+c":
			return m, tea.Quit
		}
		m.showHelp = false
		return m, nil
	}
	half := max(1, m.bodyHeight()/2)
	page := max(1, m.bodyHeight()-2)

	// Global keys.
	switch key {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "?":
		m.showHelp = true
		return m, nil
	case "tab":
		if m.focus == focusList {
			m.focus = focusDiff
		} else {
			m.focus = focusList
		}
		return m, nil
	case "/":
		m.searching = true
		m.input.SetValue("")
		m.input.Focus()
		return m, nil
	case "n":
		m.nextMatch(1)
		return m, nil
	case "p", "N":
		m.nextMatch(-1)
		return m, nil
	case "esc":
		if m.visual {
			m.visual = false
			return m, nil
		}
		m.clearSearch()
		return m, nil
	case "f":
		m.cfg.FullFile = !m.cfg.FullFile
		m.rebuildDisplay(true)
		m.recomputeMatches()
		m.countAllMatches()
		return m, nil
	case "1", "2", "3", "4":
		m.setMode(git.Mode(key[0] - '1'))
		return m, nil
	case "m":
		m.setMode(m.mode.Next())
		return m, nil
	case "+", "=":
		m.cfg.Commits++
		m.setMode(git.ModeCommits)
		return m, nil
	case "-", "_":
		if m.cfg.Commits > 1 {
			m.cfg.Commits--
		}
		m.setMode(git.ModeCommits)
		return m, nil
	case "r":
		m.refresh()
		m.message = "refreshed"
		return m, nil
	case "]", "J", "ctrl+n":
		m.stepFile(1)
		return m, nil
	case "[", "K", "ctrl+p":
		m.stepFile(-1)
		return m, nil
	case "}":
		m.jumpChange(1)
		return m, nil
	case "{":
		m.jumpChange(-1)
		return m, nil
	case "<", ",":
		m.leftW = max(16, m.leftWidth()-4)
		return m, nil
	case ">", ".":
		m.leftW = min(m.width-30, m.leftWidth()+4)
		return m, nil
	case "c":
		m.cfg.Context = (m.cfg.Context + 3) % 12
		if !m.cfg.FullFile {
			m.rebuildDisplay(true)
			m.recomputeMatches()
			m.countAllMatches()
		}
		m.message = fmt.Sprintf("context: %d lines", m.cfg.Context)
		return m, nil
	}

	if m.focus == focusList {
		switch key {
		case "j", "down":
			m.moveCursor(1)
		case "k", "up":
			m.moveCursor(-1)
		case "ctrl+d":
			m.moveCursor(half)
		case "ctrl+u":
			m.moveCursor(-half)
		case "pgdown", "ctrl+f":
			m.moveCursor(page)
		case "pgup", "ctrl+b":
			m.moveCursor(-page)
		case "g", "home":
			m.moveCursor(-len(m.rows))
		case "G", "end":
			m.moveCursor(len(m.rows))
		case "enter", "l", "right", " ", "z":
			if m.cursor < len(m.rows) && m.rows[m.cursor].isHeader() {
				m.toggleGroup()
			} else if key != "z" {
				m.focus = focusDiff
			}
		case "y":
			m.yankPath()
		case "h", "left":
			if m.cursor < len(m.rows) && !m.rows[m.cursor].isHeader() {
				// Jump to the group header.
				for i := m.cursor; i >= 0; i-- {
					if m.rows[i].isHeader() {
						m.cursor = i
						break
					}
				}
				m.clampList()
			} else if m.cursor < len(m.rows) && !m.collapsed[m.rows[m.cursor].dir] {
				m.toggleGroup()
			}
		}
		return m, nil
	}

	// Diff pane.
	switch key {
	case "j", "down":
		m.moveDiff(1)
	case "k", "up":
		m.moveDiff(-1)
	case "ctrl+d":
		m.moveDiff(half)
	case "ctrl+u":
		m.moveDiff(-half)
	case "pgdown", "ctrl+f", " ":
		m.moveDiff(page)
	case "pgup", "ctrl+b":
		m.moveDiff(-page)
	case "g", "home":
		m.moveDiff(-len(m.display))
	case "G", "end":
		m.moveDiff(len(m.display))
	case "v", "V":
		m.toggleVisual()
	case "y":
		m.yank(false)
	case "Y":
		m.yank(true)
	case "C":
		m.startComment()
	case "l", "right":
		m.xOff += 8
	case "h", "left":
		if m.xOff == 0 {
			m.focus = focusList
		}
		m.xOff = max(0, m.xOff-8)
	case "0":
		m.xOff = 0
	}
	m.clampY()
	return m, nil
}

// toggleVisual starts a line selection at the cursor, or drops the one in
// progress.
func (m *model) toggleVisual() {
	if m.visual {
		m.visual = false
		m.message = ""
		return
	}
	if len(m.display) == 0 {
		return
	}
	m.visual, m.vAnchor = true, m.dcur
}

func (m *model) setMode(mode git.Mode) {
	keep := ""
	if m.selFile >= 0 && m.selFile < len(m.files) {
		keep = m.files[m.selFile].Path
	}
	m.mode = mode
	m.reload(keep)
}

func (m *model) refresh() {
	keep := ""
	if m.selFile >= 0 && m.selFile < len(m.files) {
		keep = m.files[m.selFile].Path
	}
	y, x := m.yOff, m.xOff
	m.reload(keep)
	if m.selFile >= 0 && m.files[m.selFile].Path == keep {
		m.yOff, m.xOff = y, x
		m.clampY()
	}
}

// diffClick puts the diff cursor where the mouse went down, and turns a drag
// into a visual selection — the same span the keyboard builds with v.
func (m *model) diffClick(msg tea.MouseMsg) {
	if msg.Action == tea.MouseActionRelease {
		return
	}
	m.focus = focusDiff
	line := m.yOff + msg.Y - 1 // the header occupies row 0
	if line < 0 || line >= len(m.display) {
		return
	}
	if msg.Action == tea.MouseActionPress {
		m.dcur, m.vAnchor, m.visual = line, line, false
		return
	}
	if line != m.vAnchor {
		m.visual = true
	}
	m.dcur = line
}

func (m *model) handleMouse(msg tea.MouseMsg) {
	lw := m.leftWidth()
	inList := msg.X < lw
	switch msg.Button {
	case tea.MouseButtonWheelUp, tea.MouseButtonWheelDown:
		d := 3
		if msg.Button == tea.MouseButtonWheelUp {
			d = -3
		}
		if inList {
			m.listOff = min(max(m.listOff+d, 0), max(0, len(m.rows)-m.bodyHeight()))
		} else {
			m.yOff += d
			m.clampY()
			m.clampCursorToView()
		}
	case tea.MouseButtonWheelLeft:
		m.xOff = max(0, m.xOff-4)
	case tea.MouseButtonWheelRight:
		m.xOff += 4
	case tea.MouseButtonLeft:
		if !inList {
			m.diffClick(msg)
			return
		}
		if msg.Action != tea.MouseActionPress {
			return
		}
		m.focus = focusList
		r := m.listOff + msg.Y - 1 // header occupies row 0
		if r >= 0 && r < len(m.rows) {
			m.cursor = r
			if m.rows[r].isHeader() {
				m.toggleGroup()
			} else {
				m.selectCursor(false)
			}
		}
	}
}
