package ui

import (
	"github.com/alecthomas/chroma/v2"
	chromastyles "github.com/alecthomas/chroma/v2/styles"
	"github.com/charmbracelet/lipgloss"
)

// Background colours for diff lines.
const (
	bgAdd        = "#1f3d27"
	bgDel        = "#4a2026"
	bgAddGutter  = "#173020"
	bgDelGutter  = "#3a191e"
	bgSel        = "#334066"
	bgSelAdd     = "#2b5740"
	bgSelDel     = "#5e2f44"
	bgSelGutter  = "#44548a"
	bgCurGutter  = "#45475a"
	bgMatch      = "#6b5a00"
	bgCurMatch   = "#e0b000"
	fgCurMatch   = "#000000"
	fgGutter     = "#6c7086"
	fgGutterAdd  = "#7fbf8f"
	fgGutterDel  = "#d9868f"
	fgDim        = "#6c7086"
	bgBar        = "#1e1e2e"
	bgSelFocus   = "#3b4261"
	bgSelBlurred = "#2a2e3f"
)

type styleSet struct {
	dim, header, headerMode, headerModeActive, bar, barKey lipgloss.Style
	barVisual                                              lipgloss.Style
	listFile, listDir, listSel, listSelBlur                lipgloss.Style
	addNum, delNum                                         lipgloss.Style
	sep, sepFocus, gap, errText, helpKey, helpText         lipgloss.Style
	gutter, gutterSel                                      [3]lipgloss.Style
	gutterCur                                              lipgloss.Style
	statusColors                                           map[byte]lipgloss.Style
}

var styles = newStyleSet()

func newStyleSet() styleSet {
	c := func(s string) lipgloss.Color { return lipgloss.Color(s) }
	s := styleSet{
		dim:              lipgloss.NewStyle().Foreground(c(fgDim)),
		header:           lipgloss.NewStyle().Background(c(bgBar)).Foreground(c("#cdd6f4")),
		headerMode:       lipgloss.NewStyle().Background(c(bgBar)).Foreground(c("#7f849c")).Padding(0, 1),
		headerModeActive: lipgloss.NewStyle().Background(c("#89b4fa")).Foreground(c("#11111b")).Bold(true).Padding(0, 1),
		bar:              lipgloss.NewStyle().Background(c(bgBar)).Foreground(c("#bac2de")),
		barKey:           lipgloss.NewStyle().Background(c(bgBar)).Foreground(c("#89b4fa")).Bold(true),
		barVisual:        lipgloss.NewStyle().Background(c(bgSelGutter)).Foreground(c("#ffffff")).Bold(true),
		listFile:         lipgloss.NewStyle().Foreground(c("#cdd6f4")),
		listDir:          lipgloss.NewStyle().Foreground(c("#89b4fa")).Bold(true),
		listSel:          lipgloss.NewStyle().Background(c(bgSelFocus)).Foreground(c("#ffffff")).Bold(true),
		listSelBlur:      lipgloss.NewStyle().Background(c(bgSelBlurred)).Foreground(c("#cdd6f4")),
		addNum:           lipgloss.NewStyle().Foreground(c("#a6e3a1")),
		delNum:           lipgloss.NewStyle().Foreground(c("#f38ba8")),
		sep:              lipgloss.NewStyle().Foreground(c("#313244")),
		sepFocus:         lipgloss.NewStyle().Foreground(c("#89b4fa")),
		gap:              lipgloss.NewStyle().Foreground(c(fgDim)).Italic(true),
		errText:          lipgloss.NewStyle().Foreground(c("#f38ba8")),
		helpKey:          lipgloss.NewStyle().Foreground(c("#89b4fa")).Bold(true),
		helpText:         lipgloss.NewStyle().Foreground(c("#cdd6f4")),
		statusColors: map[byte]lipgloss.Style{
			'A': lipgloss.NewStyle().Foreground(c("#a6e3a1")).Bold(true),
			'?': lipgloss.NewStyle().Foreground(c("#94e2d5")).Bold(true),
			'D': lipgloss.NewStyle().Foreground(c("#f38ba8")).Bold(true),
			'M': lipgloss.NewStyle().Foreground(c("#f9e2af")).Bold(true),
			'R': lipgloss.NewStyle().Foreground(c("#cba6f7")).Bold(true),
			'C': lipgloss.NewStyle().Foreground(c("#cba6f7")).Bold(true),
		},
	}
	s.gutter[0] = lipgloss.NewStyle().Foreground(c(fgGutter))
	s.gutter[1] = lipgloss.NewStyle().Foreground(c(fgGutterAdd)).Background(c(bgAddGutter))
	s.gutter[2] = lipgloss.NewStyle().Foreground(c(fgGutterDel)).Background(c(bgDelGutter))
	for i, g := range s.gutter {
		s.gutterSel[i] = g.Background(c(bgSelGutter)).Foreground(c("#ffffff")).Bold(true)
	}
	s.gutterCur = s.gutter[0].Background(c(bgCurGutter)).Foreground(c("#cdd6f4"))
	return s
}

func (s styleSet) status(b byte) lipgloss.Style {
	if st, ok := s.statusColors[b]; ok {
		return st
	}
	return s.listFile
}

// Background kinds for code runs.
const (
	bgNone = iota
	bgKindAdd
	bgKindDel
	bgKindMatch
	bgKindCurMatch
	bgKindSel
	bgKindSelAdd
	bgKindSelDel
)

// selBg maps a line's own background kind to its selected counterpart, so a
// selection stays readable as an add or a removal.
func selBg(bg int) int {
	switch bg {
	case bgKindAdd:
		return bgKindSelAdd
	case bgKindDel:
		return bgKindSelDel
	}
	return bgKindSel
}

type codeStyleKey struct {
	tok chroma.TokenType
	bg  int
}

// codeStyles maps chroma tokens + background kind to lipgloss styles.
type codeStyles struct {
	chroma *chroma.Style
	cache  map[codeStyleKey]lipgloss.Style
}

func newCodeStyles(name string) *codeStyles {
	st := chromastyles.Get(name)
	if st == nil {
		st = chromastyles.Fallback
	}
	return &codeStyles{chroma: st, cache: map[codeStyleKey]lipgloss.Style{}}
}

func (c *codeStyles) get(tok chroma.TokenType, bg int) lipgloss.Style {
	k := codeStyleKey{tok, bg}
	if s, ok := c.cache[k]; ok {
		return s
	}
	s := lipgloss.NewStyle()
	if bg == bgKindCurMatch {
		s = s.Foreground(lipgloss.Color(fgCurMatch)).Background(lipgloss.Color(bgCurMatch)).Bold(true)
	} else {
		e := c.chroma.Get(tok)
		if e.Colour.IsSet() {
			s = s.Foreground(lipgloss.Color(e.Colour.String()))
		}
		if e.Bold == chroma.Yes {
			s = s.Bold(true)
		}
		if e.Italic == chroma.Yes {
			s = s.Italic(true)
		}
		switch bg {
		case bgKindAdd:
			s = s.Background(lipgloss.Color(bgAdd))
		case bgKindDel:
			s = s.Background(lipgloss.Color(bgDel))
		case bgKindMatch:
			s = s.Background(lipgloss.Color(bgMatch))
		case bgKindSel:
			s = s.Background(lipgloss.Color(bgSel))
		case bgKindSelAdd:
			s = s.Background(lipgloss.Color(bgSelAdd))
		case bgKindSelDel:
			s = s.Background(lipgloss.Color(bgSelDel))
		}
	}
	c.cache[k] = s
	return s
}
