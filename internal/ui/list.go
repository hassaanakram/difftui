package ui

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/hassaanakram/difftui/internal/git"
	"github.com/mattn/go-runewidth"
)

// row is one line of the file list: either a directory header or a file.
type row struct {
	dir     string // group directory (header and file rows)
	file    int    // index into model.files; -1 for headers
	count   int    // header: number of files in group
	added   int    // header: total added
	deleted int    // header: total deleted
}

func (r row) isHeader() bool { return r.file < 0 }

// sortFiles orders files by directory (root first) then name, so that groups
// are contiguous.
func sortFiles(files []git.File) {
	sort.SliceStable(files, func(i, j int) bool {
		di, dj := files[i].Dir(), files[j].Dir()
		if di != dj {
			if di == "" || dj == "" {
				return di == ""
			}
			return di < dj
		}
		return files[i].Path < files[j].Path
	})
}

// buildRows groups files by their parent directory (one level of grouping,
// no nesting). Files of collapsed groups are omitted.
func buildRows(files []git.File, collapsed map[string]bool) []row {
	var rows []row
	hdr := -1
	for i, f := range files {
		d := f.Dir()
		if hdr < 0 || rows[hdr].dir != d {
			rows = append(rows, row{dir: d, file: -1})
			hdr = len(rows) - 1
		}
		rows[hdr].count++
		rows[hdr].added += f.Added
		rows[hdr].deleted += f.Deleted
		if !collapsed[d] {
			rows = append(rows, row{dir: d, file: i})
		}
	}
	return rows
}

func (m *model) renderListRow(r row, width int, selected bool) string {
	var left, right string
	var st = styles.listFile
	if r.isHeader() {
		arrow := "▾"
		if m.collapsed[r.dir] {
			arrow = "▸"
		}
		name := r.dir + "/"
		if r.dir == "" {
			name = "./"
		}
		left = fmt.Sprintf("%s %s", arrow, name)
		right = fmt.Sprintf("%d", r.count)
		st = styles.listDir
	} else {
		f := m.files[r.file]
		name := filepath.Base(f.Path)
		if f.OldPath != "" && filepath.Dir(f.OldPath) == filepath.Dir(f.Path) {
			name = filepath.Base(f.OldPath) + " → " + name
		} else if f.OldPath != "" {
			name = f.OldPath + " → " + name
		}
		left = "  " + string(statusChar(f.Status)) + " " + name
		if f.Binary {
			right = "bin"
		} else {
			right = fmt.Sprintf("+%d -%d", f.Added, f.Deleted)
		}
	}

	// Fit: left is truncated before the right-hand stats.
	rw := runewidth.StringWidth(right)
	avail := width - rw - 2
	if avail < 8 {
		right, rw, avail = "", 0, width-1
	}
	left = runewidth.Truncate(left, avail, "…")
	pad := width - runewidth.StringWidth(left) - rw - 1
	if pad < 1 {
		pad = 1
	}

	if selected {
		sel := styles.listSelBlur
		if m.focus == focusList {
			sel = styles.listSel
		}
		return sel.Render(left + strings.Repeat(" ", pad) + right + " ")
	}
	if r.isHeader() {
		return st.Render(left+strings.Repeat(" ", pad)) + styles.dim.Render(right) + " "
	}
	f := m.files[r.file]
	// Colour the status letter and stats.
	body := st.Render(left)
	if len(left) > 3 && left[2] == statusChar(f.Status) {
		statusStr := styles.status(f.Status).Render(string(statusChar(f.Status)))
		body = st.Render(left[:2]) + statusStr + st.Render(left[3:])
	}
	var stats string
	if f.Binary || right == "" {
		stats = styles.dim.Render(right)
	} else {
		stats = styles.addNum.Render(fmt.Sprintf("+%d", f.Added)) + " " + styles.delNum.Render(fmt.Sprintf("-%d", f.Deleted))
	}
	return body + strings.Repeat(" ", pad) + stats + " "
}

func statusChar(s byte) byte {
	if s == 0 {
		return ' '
	}
	return s
}
