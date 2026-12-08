package agent

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHydraPanesReadsStateFiles(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)
	if err := os.MkdirAll(filepath.Join(dir, "hydra"), 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, "hydra", name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("a.json", `{"socket":"/tmp/s","pane_id":"%7","status":"IDLE"}`)
	write("b.json", `{"socket":"/tmp/s","pane_id":"%9","status":"WORKING"}`)
	write("c.json", `not json at all`)
	write("d.txt", `{"socket":"/tmp/s","pane_id":"%11"}`)

	got := hydraPanes("/tmp/s")
	if len(got) != 2 || got["%7"] != "IDLE" || got["%9"] != "WORKING" {
		t.Fatalf("got %v", got)
	}
}

func TestHydraPanesFallsBackWhenNoSocketMatches(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)
	if err := os.MkdirAll(filepath.Join(dir, "hydra"), 0o700); err != nil {
		t.Fatal(err)
	}
	body := `{"socket":"/some/other/server","pane_id":"%3","status":"IDLE"}`
	if err := os.WriteFile(filepath.Join(dir, "hydra", "a.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	// Pane ids are unique per server and the caller only looks at panes of its
	// own session, so an unrecognised socket path must not hide every agent.
	if got := hydraPanes("/tmp/s"); got["%3"] != "IDLE" {
		t.Fatalf("got %v", got)
	}
}

func TestFindWithoutTmux(t *testing.T) {
	t.Setenv("TMUX", "")
	if _, err := Find("/repo"); err != ErrNoTmux {
		t.Fatalf("err = %v, want ErrNoTmux", err)
	}
}

func TestFilterSkipsOurOwnPane(t *testing.T) {
	panes := []Target{
		{PaneID: "%1", command: "claude"},
		{PaneID: "%2", command: "difftui"},
		{PaneID: "%3", command: "claude"},
	}
	got := filter(panes, "%1", func(p Target) bool { return agentCommands[p.command] })
	if len(got) != 1 || got[0].PaneID != "%3" {
		t.Fatalf("got %+v", got)
	}
}

func TestLabel(t *testing.T) {
	if got := (&Target{WindowIndex: "4", WindowName: "my-branch"}).Label(); got != "win 4 (my-branch)" {
		t.Errorf("Label = %q", got)
	}
	if got := (&Target{WindowIndex: "2"}).Label(); got != "win 2" {
		t.Errorf("Label = %q", got)
	}
}
