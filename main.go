// Command difftui is a terminal git diff viewer.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/hassaanakram/difftui/internal/git"
	"github.com/hassaanakram/difftui/internal/ui"
)

func main() {
	var (
		modeFlag = flag.String("mode", "base", "initial mode: base, commits, push, uncommitted")
		base     = flag.String("base", "", "base branch for 'base' mode (default: origin/HEAD, origin/main, main, ...)")
		commits  = flag.Int("n", 1, "number of commits for 'commits' mode")
		context  = flag.Int("context", 3, "context lines around changes in hunk view")
		full     = flag.Bool("full", false, "start in full-file view")
		style    = flag.String("style", "monokai", "chroma syntax highlighting style")
		noMouse  = flag.Bool("no-mouse", false, "disable mouse support")
	)
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: difftui [flags] [path]\n\nFlags:\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	dir := "."
	if flag.NArg() > 0 {
		dir = flag.Arg(0)
	}
	repo, err := git.Open(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "difftui:", err)
		os.Exit(1)
	}

	var mode git.Mode
	switch strings.ToLower(*modeFlag) {
	case "base", "b":
		mode = git.ModeBase
	case "commits", "commit", "c":
		mode = git.ModeCommits
	case "push", "p":
		mode = git.ModePush
	case "uncommitted", "working", "wt", "u":
		mode = git.ModeWorking
	default:
		fmt.Fprintf(os.Stderr, "difftui: unknown mode %q\n", *modeFlag)
		os.Exit(2)
	}

	m := ui.New(repo, ui.Config{
		Mode:       mode,
		Base:       *base,
		Commits:    max(*commits, 1),
		Context:    max(*context, 0),
		FullFile:   *full,
		ChromaName: *style,
	})
	opts := []tea.ProgramOption{tea.WithAltScreen()}
	if !*noMouse {
		opts = append(opts, tea.WithMouseCellMotion())
	}
	if _, err := tea.NewProgram(m, opts...).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "difftui:", err)
		os.Exit(1)
	}
}
