package git

import (
	"strconv"
	"strings"
)

// LineKind classifies a diff line.
type LineKind int

const (
	Context LineKind = iota
	Added
	Removed
)

// Line is one line of a file diff with git's markers stripped.
type Line struct {
	Kind  LineKind
	OldNo int // 0 when not present on the old side
	NewNo int // 0 when not present on the new side
	Text  string
}

// FileDiff is a parsed single-file diff.
type FileDiff struct {
	Lines  []Line
	Binary bool
	Note   string // e.g. "mode change only"
}

// HasChanges reports whether any line is added or removed.
func (d *FileDiff) HasChanges() bool {
	for _, l := range d.Lines {
		if l.Kind != Context {
			return true
		}
	}
	return false
}

// newFileDiff builds a diff where every line of data is an addition.
func newFileDiff(data []byte) *FileDiff {
	s := strings.TrimSuffix(string(data), "\n")
	d := &FileDiff{}
	if len(data) == 0 {
		d.Note = "empty file"
		return d
	}
	for i, t := range strings.Split(s, "\n") {
		d.Lines = append(d.Lines, Line{Kind: Added, NewNo: i + 1, Text: strings.TrimSuffix(t, "\r")})
	}
	return d
}

// ParseDiff parses `git diff` output for a single file, discarding headers,
// hunk markers and "\ No newline" notices.
func ParseDiff(out string) *FileDiff {
	d := &FileDiff{}
	var oldNo, newNo int
	inHunk := false
	var notes []string
	for _, raw := range strings.Split(out, "\n") {
		if strings.HasPrefix(raw, "@@") {
			inHunk = true
			oldNo, newNo = parseHunkHeader(raw)
			continue
		}
		if !inHunk {
			switch {
			case strings.HasPrefix(raw, "Binary files"), strings.HasPrefix(raw, "GIT binary patch"):
				d.Binary = true
			case strings.HasPrefix(raw, "old mode"), strings.HasPrefix(raw, "new mode"):
				notes = append(notes, raw)
			}
			continue
		}
		if raw == "" {
			continue
		}
		text := strings.TrimSuffix(raw[1:], "\r")
		switch raw[0] {
		case ' ':
			d.Lines = append(d.Lines, Line{Kind: Context, OldNo: oldNo, NewNo: newNo, Text: text})
			oldNo++
			newNo++
		case '+':
			d.Lines = append(d.Lines, Line{Kind: Added, NewNo: newNo, Text: text})
			newNo++
		case '-':
			d.Lines = append(d.Lines, Line{Kind: Removed, OldNo: oldNo, Text: text})
			oldNo++
		case '\\':
			// "\ No newline at end of file"
		case 'd':
			// Next file header (shouldn't happen for single-file diffs).
			inHunk = false
		}
	}
	if len(d.Lines) == 0 && !d.Binary && len(notes) > 0 {
		d.Note = strings.Join(notes, ", ")
	}
	return d
}

// parseHunkHeader parses "@@ -a,b +c,d @@" returning the starting line numbers.
func parseHunkHeader(h string) (oldStart, newStart int) {
	fields := strings.Fields(h)
	for _, f := range fields[1:] {
		if f == "@@" {
			break
		}
		num := strings.SplitN(f[1:], ",", 2)[0]
		n, _ := strconv.Atoi(num)
		if f[0] == '-' {
			oldStart = n
		} else if f[0] == '+' {
			newStart = n
		}
	}
	return
}
