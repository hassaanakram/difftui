// Package clip copies text out of difftui: to the system clipboard, and —
// when running inside tmux — to the tmux paste buffer as well, so the text is
// available to `prefix + ]` in any other pane.
package clip

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// Copy puts text on the system clipboard and, inside tmux, in the tmux buffer.
// It reports the destinations it reached, e.g. "clipboard + tmux buffer".
func Copy(text string) (string, error) {
	var reached []string
	var errs []error

	if os.Getenv("TMUX") != "" {
		if err := pipe(text, "tmux", "load-buffer", "-"); err != nil {
			errs = append(errs, fmt.Errorf("tmux buffer: %w", err))
		} else {
			reached = append(reached, "tmux buffer")
		}
	}

	switch err := system(text); {
	case err == nil:
		reached = append(reached, "clipboard")
	case errors.Is(err, errNoTool):
		// No native tool: ask the terminal itself to hold the text (OSC 52).
		if err := osc52(text); err == nil {
			reached = append(reached, "terminal clipboard")
		} else {
			errs = append(errs, err)
		}
	default:
		errs = append(errs, err)
	}

	if len(reached) == 0 {
		return "", errors.Join(errs...)
	}
	return strings.Join(reached, " + "), nil
}

var errNoTool = errors.New("no clipboard tool found")

// system writes text to the platform's clipboard utility, trying each
// candidate in turn and giving up with errNoTool when none is installed.
func system(text string) error {
	var cands [][]string
	switch runtime.GOOS {
	case "darwin":
		cands = [][]string{{"pbcopy"}}
	case "windows":
		cands = [][]string{{"clip.exe"}}
	default:
		cands = [][]string{
			{"wl-copy"},
			{"xclip", "-selection", "clipboard"},
			{"xsel", "--clipboard", "--input"},
			{"clip.exe"}, // WSL
		}
	}
	for _, c := range cands {
		if _, err := exec.LookPath(c[0]); err != nil {
			continue
		}
		return pipe(text, c[0], c[1:]...)
	}
	return errNoTool
}

func pipe(text, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdin = strings.NewReader(text)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return errors.New(msg)
		}
		return err
	}
	return nil
}
