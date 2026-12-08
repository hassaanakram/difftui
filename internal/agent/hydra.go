package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// hydraState is the subset of hydra's per-pane state file difftui needs.
// hydra writes one of these per live agent; anything else in the file is
// hydra's business and ignored here.
type hydraState struct {
	Socket string `json:"socket"`
	PaneID string `json:"pane_id"`
	Status string `json:"status"`
}

// hydraPanes maps pane id to lifecycle status for every agent hydra currently
// tracks on socket. Empty when hydra isn't installed or has no live agents —
// callers fall back to matching the pane's command.
func hydraPanes(socket string) map[string]string {
	out := map[string]string{}
	entries, err := os.ReadDir(hydraRuntimeDir())
	if err != nil {
		return out
	}
	var anySocket []hydraState
	for _, e := range entries {
		if filepath.Ext(e.Name()) != ".json" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(hydraRuntimeDir(), e.Name()))
		if err != nil {
			continue
		}
		var st hydraState
		if json.Unmarshal(data, &st) != nil || st.PaneID == "" {
			continue
		}
		anySocket = append(anySocket, st)
		if sameDir(st.Socket, socket) {
			out[st.PaneID] = st.Status
		}
	}
	// A socket path that doesn't normalize the same way (nested servers, an
	// unusual $TMUX) shouldn't lose us every agent: pane ids are unique per
	// server anyway, and the caller only ever looks at panes of its own session.
	if len(out) == 0 {
		for _, st := range anySocket {
			out[st.PaneID] = st.Status
		}
	}
	return out
}

// hydraRuntimeDir mirrors hydra's own choice of runtime directory:
// $XDG_RUNTIME_DIR/hydra, else <temp>/hydra-<user>.
func hydraRuntimeDir() string {
	if x := os.Getenv("XDG_RUNTIME_DIR"); x != "" {
		return filepath.Join(x, "hydra")
	}
	user := os.Getenv("USER")
	if user == "" {
		user = "unknown"
	}
	return filepath.Join(os.TempDir(), "hydra-"+user)
}
