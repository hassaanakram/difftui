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
	case tea.KeyMsg:
		if m.searching {
			return m.updateSearch(msg)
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
		m.yOff++
	case "k", "up":
		m.yOff--
	case "ctrl+d":
		m.yOff += half
	case "ctrl+u":
		m.yOff -= half
	case "pgdown", "ctrl+f", " ":
		m.yOff += page
	case "pgup", "ctrl+b":
		m.yOff -= page
	case "g", "home":
		m.yOff = 0
	case "G", "end":
		m.yOff = len(m.display)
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
		}
	case tea.MouseButtonWheelLeft:
		m.xOff = max(0, m.xOff-4)
	case tea.MouseButtonWheelRight:
		m.xOff += 4
	case tea.MouseButtonLeft:
		if msg.Action != tea.MouseActionPress {
			return
		}
		if !inList {
			m.focus = focusDiff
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
