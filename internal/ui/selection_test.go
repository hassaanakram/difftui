package ui

import (
	"strings"
	"testing"

	"github.com/hassaanakram/difftui/internal/git"
)

// mkModel builds a model over one file whose diff is described by kinds, with
// the whole file displayed.
func mkModel(kinds string) *model {
	d := &git.FileDiff{}
	oldNo, newNo := 0, 0
	for i, k := range kinds {
		l := git.Line{Text: string(rune('a' + i))}
		switch k {
		case '+':
			newNo++
			l.Kind, l.NewNo = git.Added, newNo
		case '-':
			oldNo++
			l.Kind, l.OldNo = git.Removed, oldNo
		default:
			oldNo, newNo = oldNo+1, newNo+1
			l.OldNo, l.NewNo = oldNo, newNo
		}
		d.Lines = append(d.Lines, l)
	}
	m := &model{
		cfg:     Config{FullFile: true},
		files:   []git.File{{Path: "internal/ui/model.go"}},
		selFile: 0,
		cache:   map[string]*fileView{"internal/ui/model.go": {diff: d}},
	}
	m.display = m.buildDisplay(m.cache["internal/ui/model.go"])
	return m
}

func TestGatherSingleLineAndRange(t *testing.T) {
	m := mkModel(".+-.")
	m.dcur = 1
	sel := m.gather()
	if sel == nil || len(sel.lines) != 1 {
		t.Fatalf("cursor-only selection: %+v", sel)
	}
	if got := sel.ref(); got != "internal/ui/model.go:2" {
		t.Errorf("single-line ref = %q", got)
	}
	m.visual, m.vAnchor, m.dcur = true, 3, 0 // selected backwards
	sel = m.gather()
	if len(sel.lines) != 4 {
		t.Fatalf("got %d lines", len(sel.lines))
	}
	if got := sel.ref(); got != "internal/ui/model.go:1-3" {
		t.Errorf("range ref = %q", got)
	}
}

func TestGatherSkipsGapsAndFlagsThem(t *testing.T) {
	m := mkModel("+..........+")
	m.cfg.FullFile, m.cfg.Context = false, 1
	m.display = m.buildDisplay(m.cache["internal/ui/model.go"])
	m.visual, m.vAnchor, m.dcur = true, 0, len(m.display)-1
	sel := m.gather()
	if !sel.elided {
		t.Error("a selection spanning a collapsed run should be marked elided")
	}
	for _, l := range sel.lines {
		if l.Text == "" {
			t.Error("gap markers leaked into the selection")
		}
	}
}

func TestPlainDropsRemovedLines(t *testing.T) {
	m := mkModel("-+.")
	m.visual, m.vAnchor, m.dcur = true, 0, 2
	text, skipped := m.gather().plain()
	if skipped != 1 {
		t.Errorf("skipped = %d, want 1", skipped)
	}
	if text != "b\nc" {
		t.Errorf("plain = %q", text)
	}
}

func TestPlainKeepsAnAllRemovedSelection(t *testing.T) {
	m := mkModel("--")
	m.visual, m.vAnchor, m.dcur = true, 0, 1
	text, skipped := m.gather().plain()
	if text != "a\nb" || skipped != 0 {
		t.Errorf("plain = %q, skipped = %d", text, skipped)
	}
}

func TestBlockKeepsMarkers(t *testing.T) {
	m := mkModel(".+-")
	m.visual, m.vAnchor, m.dcur = true, 0, 2
	got := m.gather().block()
	want := "internal/ui/model.go:1-2\n```diff\n a\n+b\n-c\n```"
	if got != want {
		t.Errorf("block =\n%s\nwant\n%s", got, want)
	}
}

func TestGatherEmptyWithoutAFile(t *testing.T) {
	m := &model{selFile: -1}
	if m.gather() != nil {
		t.Error("no file selected should gather nothing")
	}
}

func TestMoveDiffScrollsOnlyAtTheEdge(t *testing.T) {
	m := mkModel(strings.Repeat(".", 20))
	m.height = 12 // bodyHeight 10
	m.moveDiff(5)
	if m.dcur != 5 || m.yOff != 0 {
		t.Errorf("inside the viewport: dcur=%d yOff=%d", m.dcur, m.yOff)
	}
	m.moveDiff(8)
	if m.dcur != 13 || m.yOff != 4 {
		t.Errorf("past the bottom: dcur=%d yOff=%d", m.dcur, m.yOff)
	}
	m.moveDiff(100)
	if m.dcur != 19 {
		t.Errorf("clamped to the last line: dcur=%d", m.dcur)
	}
}
