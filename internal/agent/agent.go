// Package agent locates the coding agent that shares difftui's tmux session
// and delivers text to its prompt.
//
// difftui is normally launched by hydra as one window of a per-worktree tmux
// session, next to the window running the agent. Finding "the" agent is
// therefore a matter of looking at the sibling windows: hydra's Claude Code
// hooks drop a state file per agent pane, so an intersection of "panes in my
// session" with "panes hydra knows about" identifies it exactly. Without
// hydra we fall back to matching the pane's running command.
package agent

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Target is a tmux pane running an agent.
type Target struct {
	Socket      string
	PaneID      string
	WindowIndex string
	WindowName  string
	Cwd         string
	Status      string // hydra's lifecycle status, "" when hydra isn't involved

	command string // pane_current_command, for the hydra-less fallback
}

// Label is a short human description for the status bar, e.g. "win 4 (feature-x)".
func (t *Target) Label() string {
	s := "win " + t.WindowIndex
	if t.WindowName != "" {
		s += " (" + t.WindowName + ")"
	}
	return s
}

// commands that identify an agent pane when hydra state isn't available.
var agentCommands = map[string]bool{
	"claude": true, "codex": true, "aider": true, "opencode": true,
	"cursor-agent": true, "gemini": true, "crush": true,
}

// ErrNoTmux is returned when difftui isn't running inside tmux at all.
var ErrNoTmux = errors.New("not running inside tmux")

// Find returns the agent pane sharing difftui's tmux session. When several
// qualify, the one whose working directory is repoRoot wins.
//
// $DIFFTUI_AGENT_PANE overrides the search with an explicit pane id (%7) for
// setups this heuristic doesn't fit.
func Find(repoRoot string) (*Target, error) {
	tmuxEnv := os.Getenv("TMUX")
	if tmuxEnv == "" {
		return nil, ErrNoTmux
	}
	socket := strings.SplitN(tmuxEnv, ",", 2)[0]
	self := os.Getenv("TMUX_PANE")

	session, err := output(socket, "display-message", "-p", "-t", self, "-F", "#{session_id}")
	if err != nil {
		return nil, fmt.Errorf("asking tmux for the current session: %w", err)
	}
	panes, err := listPanes(socket, strings.TrimSpace(session))
	if err != nil {
		return nil, err
	}

	if want := strings.TrimSpace(os.Getenv("DIFFTUI_AGENT_PANE")); want != "" {
		for _, p := range panes {
			if p.PaneID == want {
				return &p, nil
			}
		}
		return nil, fmt.Errorf("DIFFTUI_AGENT_PANE=%s is not a pane of this session", want)
	}

	known := hydraPanes(socket)
	cands := filter(panes, self, func(p Target) bool {
		_, ok := known[p.PaneID]
		return ok
	})
	if len(cands) == 0 {
		cands = filter(panes, self, func(p Target) bool { return agentCommands[p.command] })
	}
	if len(cands) == 0 {
		return nil, errors.New("no agent pane in this tmux session")
	}
	for i := range cands {
		if sameDir(cands[i].Cwd, repoRoot) {
			cands[i].Status = known[cands[i].PaneID]
			return &cands[i], nil
		}
	}
	cands[0].Status = known[cands[0].PaneID]
	return &cands[0], nil
}

// Send pastes text into the agent's prompt and submits it. tmux's paste-buffer
// is used rather than send-keys so the text arrives as one bracketed paste:
// send-keys would turn every newline into a submit, cutting a multi-line
// message into fragments.
func (t *Target) Send(text string) error {
	buf := fmt.Sprintf("difftui-%d", os.Getpid())
	cmd := exec.Command("tmux", "-S", t.Socket, "load-buffer", "-b", buf, "-")
	cmd.Stdin = strings.NewReader(text)
	if out, err := cmd.CombinedOutput(); err != nil {
		return tmuxErr("load-buffer", out, err)
	}
	// -p brackets the paste, -d drops the buffer afterwards.
	if _, err := output(t.Socket, "paste-buffer", "-b", buf, "-t", t.PaneID, "-p", "-d"); err != nil {
		_, _ = output(t.Socket, "delete-buffer", "-b", buf)
		return err
	}
	// Claude Code coalesces a paste burst before it redraws its prompt; a
	// submit that lands inside that window can be swallowed. A short pause
	// costs nothing here — Send already runs off the UI loop.
	time.Sleep(150 * time.Millisecond)
	if _, err := output(t.Socket, "send-keys", "-t", t.PaneID, "Enter"); err != nil {
		return err
	}
	return nil
}

// ---- tmux plumbing ------------------------------------------------------

func listPanes(socket, session string) ([]Target, error) {
	const format = "#{pane_id}\t#{window_index}\t#{window_name}\t#{pane_current_command}\t#{pane_current_path}"
	out, err := output(socket, "list-panes", "-s", "-t", session, "-F", format)
	if err != nil {
		return nil, fmt.Errorf("listing tmux panes: %w", err)
	}
	var panes []Target
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		f := strings.Split(line, "\t")
		if len(f) < 5 {
			continue
		}
		panes = append(panes, Target{
			Socket: socket, PaneID: f[0], WindowIndex: f[1], WindowName: f[2],
			command: f[3], Cwd: f[4],
		})
	}
	return panes, nil
}

func filter(panes []Target, self string, ok func(Target) bool) []Target {
	var out []Target
	for _, p := range panes {
		if p.PaneID != self && ok(p) {
			out = append(out, p)
		}
	}
	return out
}

func output(socket string, args ...string) (string, error) {
	full := append([]string{"-S", socket}, args...)
	out, err := exec.Command("tmux", full...).CombinedOutput()
	if err != nil {
		return "", tmuxErr(args[0], out, err)
	}
	return string(out), nil
}

func tmuxErr(what string, out []byte, err error) error {
	if msg := strings.TrimSpace(string(out)); msg != "" {
		return fmt.Errorf("tmux %s: %s", what, msg)
	}
	return fmt.Errorf("tmux %s: %w", what, err)
}

// sameDir compares two paths through symlinks, so /tmp and /private/tmp on
// macOS don't read as different worktrees.
func sameDir(a, b string) bool {
	if a == b {
		return true
	}
	ra, err1 := filepath.EvalSymlinks(a)
	rb, err2 := filepath.EvalSymlinks(b)
	return err1 == nil && err2 == nil && ra == rb
}
