// Package highlight tokenizes diff content with chroma, keeping multi-line
// constructs (block comments, strings) correct by lexing the reconstructed
// old and new files as wholes rather than line by line.
package highlight

import (
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/hassaanakram/difftui/internal/git"
)

// Span is a run of text sharing a token type.
type Span struct {
	Text  string
	Token chroma.TokenType
}

// TabWidth is used to expand tabs before rendering.
const TabWidth = 4

// ExpandTabs replaces tabs with spaces aligned to TabWidth.
func ExpandTabs(s string) string {
	if !strings.Contains(s, "\t") {
		return s
	}
	var b strings.Builder
	col := 0
	for _, r := range s {
		if r == '\t' {
			n := TabWidth - col%TabWidth
			b.WriteString(strings.Repeat(" ", n))
			col += n
			continue
		}
		b.WriteRune(r)
		col++
	}
	return b.String()
}

// maxHighlightBytes disables highlighting for very large files.
const maxHighlightBytes = 2 << 20

// Lines returns, for every line in d, its highlighted spans. Line text is
// tab-expanded. If no lexer matches, each line is a single plain span.
func Lines(filename string, d *git.FileDiff) [][]Span {
	out := make([][]Span, len(d.Lines))
	var oldB, newB strings.Builder
	var oldIdx, newIdx []int // diff line index for each old/new line
	for i, l := range d.Lines {
		t := ExpandTabs(l.Text)
		if l.Kind != git.Added {
			oldB.WriteString(t)
			oldB.WriteByte('\n')
			oldIdx = append(oldIdx, i)
		}
		if l.Kind != git.Removed {
			newB.WriteString(t)
			newB.WriteByte('\n')
			newIdx = append(newIdx, i)
		}
	}

	lexer := lexers.Match(filename)
	if lexer == nil {
		sample := newB.String()
		if sample == "" {
			sample = oldB.String()
		}
		lexer = lexers.Analyse(sample)
	}
	if lexer == nil || oldB.Len()+newB.Len() > maxHighlightBytes {
		for i, l := range d.Lines {
			out[i] = []Span{{Text: ExpandTabs(l.Text), Token: chroma.Text}}
		}
		return out
	}
	lexer = chroma.Coalesce(lexer)

	apply := func(src string, idx []int, want func(git.LineKind) bool) {
		lines := tokenizeLines(lexer, src)
		for n, di := range idx {
			if n >= len(lines) || !want(d.Lines[di].Kind) {
				continue
			}
			out[di] = lines[n]
		}
	}
	// Context lines take the new side's highlighting.
	apply(newB.String(), newIdx, func(k git.LineKind) bool { return true })
	apply(oldB.String(), oldIdx, func(k git.LineKind) bool { return k == git.Removed })

	for i, l := range d.Lines {
		if out[i] == nil && l.Text != "" {
			out[i] = []Span{{Text: ExpandTabs(l.Text), Token: chroma.Text}}
		}
	}
	return out
}

func tokenizeLines(lexer chroma.Lexer, src string) [][]Span {
	it, err := lexer.Tokenise(nil, src)
	if err != nil {
		return nil
	}
	var lines [][]Span
	var cur []Span
	for _, tok := range it.Tokens() {
		parts := strings.Split(tok.Value, "\n")
		for i, p := range parts {
			if i > 0 {
				lines = append(lines, cur)
				cur = nil
			}
			if p != "" {
				cur = append(cur, Span{Text: p, Token: tok.Type})
			}
		}
	}
	if cur != nil {
		lines = append(lines, cur)
	}
	return lines
}
