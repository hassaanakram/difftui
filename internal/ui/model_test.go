package ui

import (
	"testing"

	"github.com/hassaanakram/difftui/internal/git"
	"github.com/hassaanakram/difftui/internal/highlight"
)

func mkView(kinds string) *fileView {
	d := &git.FileDiff{}
	for _, k := range kinds {
		l := git.Line{Text: "x"}
		switch k {
		case '+':
			l.Kind = git.Added
		case '-':
			l.Kind = git.Removed
		}
		d.Lines = append(d.Lines, l)
	}
	return &fileView{diff: d}
}

func TestBuildDisplayHunks(t *testing.T) {
	m := &model{cfg: Config{Context: 1}}
	//                 0123456789
	fv := mkView("....+.....-...")
	got := m.buildDisplay(fv)
	// gap(3) 3 4 5 gap(3) 9 10 11 gap(2)
	want := []dline{{-1, 3}, {3, 0}, {4, 0}, {5, 0}, {-1, 3}, {9, 0}, {10, 0}, {11, 0}, {-1, 2}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("at %d got %+v want %+v (all %+v)", i, got[i], want[i], got)
		}
	}
	m.cfg.FullFile = true
	if n := len(m.buildDisplay(fv)); n != 14 {
		t.Fatalf("full view: %d lines", n)
	}
}

func TestHighlightAlignment(t *testing.T) {
	d := &git.FileDiff{Lines: []git.Line{
		{Kind: git.Context, Text: "/* start"},
		{Kind: git.Removed, Text: "old */"},
		{Kind: git.Added, Text: "new\tline */"},
		{Kind: git.Context, Text: "x := 1"},
	}}
	spans := highlight.Lines("a.go", d)
	join := func(i int) string {
		s := ""
		for _, sp := range spans[i] {
			s += sp.Text
		}
		return s
	}
	for i, l := range d.Lines {
		if got, want := join(i), highlight.ExpandTabs(l.Text); got != want {
			t.Errorf("line %d: got %q want %q", i, got, want)
		}
	}
}

func TestSearchSmartCase(t *testing.T) {
	if !compileQuery("foo").MatchString("FOO") {
		t.Error("lowercase query should be case-insensitive")
	}
	if compileQuery("Foo").MatchString("foo") {
		t.Error("mixed-case query should be case-sensitive")
	}
	if !compileQuery("a.b(").MatchString("a.b(") {
		t.Error("query should be literal")
	}
}
