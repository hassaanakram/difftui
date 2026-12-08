// Package ui implements the bubbletea interface for difftui.
package ui

import (
	"fmt"
	"regexp"
	"strings"
	"sync"
	"unicode"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/hassaanakram/difftui/internal/agent"
	"github.com/hassaanakram/difftui/internal/git"
	"github.com/hassaanakram/difftui/internal/highlight"
)

type focus int

const (
	focusList focus = iota
	focusDiff
)

// Config is the initial configuration.
type Config struct {
	Mode       git.Mode
	Base       string
	Commits    int
	Context    int
	FullFile   bool
	ChromaName string
}

// fileView is a loaded, highlighted file diff.
type fileView struct {
	diff  *git.FileDiff
	spans [][]highlight.Span
	texts []string // tab-expanded plain text per line (for search)
	err   error
}

// dline is one displayed line in the diff pane: either a diff line (idx >= 0)
// or a gap marker standing in for `gap` hidden unchanged lines.
type dline struct {
	idx int
	gap int
}

type match struct {
	line       int // index into display
	start, end int // byte offsets into texts[idx]
}

type model struct {
	repo *git.Repo
	cfg  Config

	mode    git.Mode
	spec    git.Spec
	specErr error

	files     []git.File
	rows      []row
	collapsed map[string]bool
	cursor    int // index into rows
	listOff   int
	selFile   int // index into files; -1 if none

	cache   map[string]*fileView
	display []dline
	yOff    int
	xOff    int
	dcur    int // cursor line in the diff pane; index into display

	// Line selection in the diff pane, and the comment prompt it feeds.
	visual     bool
	vAnchor    int // display index the visual selection started from
	commenting bool
	comment    textinput.Model
	pending    *selection    // selection frozen while the prompt is open
	target     *agent.Target // agent the pending comment goes to

	focus    focus
	width    int
	height   int
	leftW    int
	showHelp bool
	message  string

	searching bool
	input     textinput.Model
	query     string
	re        *regexp.Regexp
	matches   []match // matches in the selected file
	curMatch  int

	fileMatches  []int // match count per file (indexed like files)
	totalMatches int
	matchFiles   int

	code *codeStyles
}

// New creates the model.
func New(repo *git.Repo, cfg Config) tea.Model {
	ti := textinput.New()
	ti.Prompt = "/"
	ti.CharLimit = 256
	ci := textinput.New()
	ci.Prompt = "comment ❯ "
	ci.CharLimit = 1024
	m := &model{
		repo:      repo,
		cfg:       cfg,
		mode:      cfg.Mode,
		collapsed: map[string]bool{},
		cache:     map[string]*fileView{},
		selFile:   -1,
		input:     ti,
		comment:   ci,
		code:      newCodeStyles(cfg.ChromaName),
		leftW:     0,
	}
	m.reload("")
	return m
}

func (m *model) Init() tea.Cmd { return nil }

// reload resolves the current mode and reloads the file list, trying to keep
// keepPath selected.
func (m *model) reload(keepPath string) {
	m.cache = map[string]*fileView{}
	m.files = nil
	m.specErr = nil
	m.spec, m.specErr = m.repo.Resolve(m.mode, git.Options{Base: m.cfg.Base, Commits: m.cfg.Commits})
	if m.specErr == nil {
		files, err := m.repo.Files(m.spec)
		if err != nil {
			m.specErr = err
		} else {
			sortFiles(files)
			m.files = files
		}
	}
	m.rows = buildRows(m.files, m.collapsed)
	m.selFile = -1
	m.cursor = 0
	target := -1
	for i, r := range m.rows {
		if r.isHeader() {
			continue
		}
		if target < 0 || m.files[r.file].Path == keepPath {
			target = i
		}
		if m.files[r.file].Path == keepPath {
			break
		}
	}
	if target >= 0 {
		m.cursor = target
	}
	m.listOff = 0
	m.selectCursor(true)
	m.countAllMatches()
}

// selectCursor loads the file under the cursor, if it's a file row.
func (m *model) selectCursor(force bool) {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		if force {
			m.selFile = -1
			m.display = nil
			m.recomputeMatches()
		}
		return
	}
	r := m.rows[m.cursor]
	if r.isHeader() {
		return
	}
	if r.file == m.selFile && !force {
		return
	}
	m.selFile = r.file
	m.xOff = 0
	m.visual = false
	m.rebuildDisplay(false)
	m.recomputeMatches()
	m.curMatch = 0
}

func (m *model) load(i int) *fileView {
	f := m.files[i]
	if fv, ok := m.cache[f.Path]; ok {
		return fv
	}
	fv := buildFileView(m.repo, m.spec, f)
	m.cache[f.Path] = fv
	return fv
}

// buildFileView fetches and highlights one file's diff. Safe for concurrent use.
func buildFileView(repo *git.Repo, spec git.Spec, f git.File) *fileView {
	fv := &fileView{}
	fv.diff, fv.err = repo.Diff(spec, f)
	if fv.err == nil && !fv.diff.Binary {
		fv.spans = highlight.Lines(f.Path, fv.diff)
		fv.texts = make([]string, len(fv.spans))
		for j, sp := range fv.spans {
			var b strings.Builder
			for _, s := range sp {
				b.WriteString(s.Text)
			}
			fv.texts[j] = b.String()
		}
	}
	return fv
}

// loadAll loads every file's diff into the cache, fetching in parallel.
func (m *model) loadAll() {
	var todo []int
	for i, f := range m.files {
		if _, ok := m.cache[f.Path]; !ok {
			todo = append(todo, i)
		}
	}
	if len(todo) == 0 {
		return
	}
	results := make([]*fileView, len(todo))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < min(8, len(todo)); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				results[j] = buildFileView(m.repo, m.spec, m.files[todo[j]])
			}
		}()
	}
	for j := range todo {
		jobs <- j
	}
	close(jobs)
	wg.Wait()
	for j, i := range todo {
		m.cache[m.files[i].Path] = results[j]
	}
}

func (m *model) current() *fileView {
	if m.selFile < 0 || m.selFile >= len(m.files) {
		return nil
	}
	return m.load(m.selFile)
}

// buildDisplay computes the visible lines for fv in the current view mode.
func (m *model) buildDisplay(fv *fileView) []dline {
	if fv == nil || fv.err != nil || fv.diff == nil {
		return nil
	}
	lines := fv.diff.Lines
	if m.cfg.FullFile {
		out := make([]dline, len(lines))
		for i := range lines {
			out[i] = dline{idx: i}
		}
		return out
	}
	ctx := m.cfg.Context
	keep := make([]bool, len(lines))
	last := -1 << 30
	for i, l := range lines { // forward pass: within ctx after a change
		if l.Kind != git.Context {
			last = i
		}
		if i-last <= ctx {
			keep[i] = true
		}
	}
	next := 1 << 30
	for i := len(lines) - 1; i >= 0; i-- { // backward pass: within ctx before a change
		if lines[i].Kind != git.Context {
			next = i
		}
		if next-i <= ctx {
			keep[i] = true
		}
	}
	var out []dline
	gap := 0
	for i := range lines {
		if !keep[i] {
			gap++
			continue
		}
		if gap > 0 {
			out = append(out, dline{idx: -1, gap: gap})
			gap = 0
		}
		out = append(out, dline{idx: i})
	}
	if gap > 0 && len(out) > 0 {
		out = append(out, dline{idx: -1, gap: gap})
	}
	return out
}

// rebuildDisplay recomputes display lines. When keepPos is true the line at
// the top of the viewport is preserved across view-mode switches.
func (m *model) rebuildDisplay(keepPos bool) {
	anchor := -1
	if keepPos {
		for i := m.yOff; i < len(m.display); i++ {
			if m.display[i].idx >= 0 {
				anchor = m.display[i].idx
				break
			}
		}
	}
	fv := m.current()
	m.display = m.buildDisplay(fv)
	m.yOff = 0
	if anchor >= 0 {
		for i, d := range m.display {
			if d.idx >= anchor {
				m.yOff = i
				break
			}
		}
	} else if m.cfg.FullFile && fv != nil && fv.diff != nil {
		// Jump near the first change.
		for i, d := range m.display {
			if d.idx >= 0 && fv.diff.Lines[d.idx].Kind != git.Context {
				m.yOff = max(0, i-m.cfg.Context)
				break
			}
		}
	}
	m.clampY()
	m.visual = false // display indices just changed; any selection is stale
	m.dcur = m.yOff
	m.clampCursorToView()
}

func (m *model) bodyHeight() int { return max(1, m.height-2) }

func (m *model) clampY() {
	maxY := max(0, len(m.display)-m.bodyHeight())
	m.yOff = min(max(m.yOff, 0), maxY)
}

// moveDiff moves the diff-pane cursor, scrolling only once it would leave the
// viewport — so holding j still scrolls, but there is always a line the
// selection keys can act on.
func (m *model) moveDiff(delta int) {
	if len(m.display) == 0 {
		return
	}
	m.dcur = min(max(m.dcur+delta, 0), len(m.display)-1)
	m.scrollToCursor()
}

func (m *model) scrollToCursor() {
	h := m.bodyHeight()
	if m.dcur < m.yOff {
		m.yOff = m.dcur
	}
	if m.dcur >= m.yOff+h {
		m.yOff = m.dcur - h + 1
	}
	m.clampY()
}

// clampCursorToView pulls the cursor back into the viewport after something
// else moved the viewport (mouse wheel, search jump, change jump). In visual
// mode the selection end is the cursor, so it is left alone.
func (m *model) clampCursorToView() {
	if len(m.display) == 0 {
		m.dcur = 0
		return
	}
	if m.visual {
		m.dcur = min(max(m.dcur, 0), len(m.display)-1)
		return
	}
	h := m.bodyHeight()
	m.dcur = min(max(m.dcur, m.yOff), min(m.yOff+h-1, len(m.display)-1))
}

func (m *model) clampList() {
	h := m.bodyHeight()
	if m.cursor < m.listOff {
		m.listOff = m.cursor
	}
	if m.cursor >= m.listOff+h {
		m.listOff = m.cursor - h + 1
	}
	m.listOff = min(max(m.listOff, 0), max(0, len(m.rows)-h))
}

func (m *model) leftWidth() int {
	w := m.leftW
	if w <= 0 {
		w = min(max(m.width*3/10, 24), 50)
	}
	return max(1, min(w, m.width-20, m.width/2))
}

func (m *model) moveCursor(delta int) {
	if len(m.rows) == 0 {
		return
	}
	m.cursor = min(max(m.cursor+delta, 0), len(m.rows)-1)
	m.clampList()
	m.selectCursor(false)
}

// stepFile moves to the next/previous file row, skipping headers.
func (m *model) stepFile(dir int) bool {
	for i := m.cursor + dir; i >= 0 && i < len(m.rows); i += dir {
		if !m.rows[i].isHeader() {
			m.cursor = i
			m.clampList()
			m.selectCursor(false)
			return true
		}
	}
	return false
}

func (m *model) toggleGroup() {
	if m.cursor >= len(m.rows) {
		return
	}
	dir := m.rows[m.cursor].dir
	m.collapsed[dir] = !m.collapsed[dir]
	m.rows = buildRows(m.files, m.collapsed)
	for i, r := range m.rows {
		if r.isHeader() && r.dir == dir {
			m.cursor = i
			break
		}
	}
	m.clampList()
}

// rowForFile returns the row index for a file, expanding its group if needed.
func (m *model) rowForFile(fi int) int {
	d := m.files[fi].Dir()
	if m.collapsed[d] {
		m.collapsed[d] = false
		m.rows = buildRows(m.files, m.collapsed)
	}
	for i, r := range m.rows {
		if r.file == fi {
			return i
		}
	}
	return -1
}

func (m *model) selectFile(fi int) {
	if r := m.rowForFile(fi); r >= 0 {
		m.cursor = r
		m.clampList()
		m.selectCursor(false)
	}
}

// ---- search -------------------------------------------------------------

func compileQuery(q string) *regexp.Regexp {
	if q == "" {
		return nil
	}
	pat := regexp.QuoteMeta(q)
	smartCase := true
	for _, r := range q {
		if unicode.IsUpper(r) {
			smartCase = false
			break
		}
	}
	if smartCase {
		pat = "(?i)" + pat
	}
	return regexp.MustCompile(pat)
}

func (m *model) findMatches(fv *fileView, display []dline) []match {
	if m.re == nil || fv == nil || fv.texts == nil {
		return nil
	}
	var out []match
	for i, d := range display {
		if d.idx < 0 {
			continue
		}
		for _, loc := range m.re.FindAllStringIndex(fv.texts[d.idx], -1) {
			out = append(out, match{line: i, start: loc[0], end: loc[1]})
		}
	}
	return out
}

func (m *model) recomputeMatches() {
	m.matches = m.findMatches(m.current(), m.display)
	if m.curMatch >= len(m.matches) {
		m.curMatch = 0
	}
}

func (m *model) scrollToMatch() {
	if m.curMatch < 0 || m.curMatch >= len(m.matches) {
		return
	}
	line := m.matches[m.curMatch].line
	h := m.bodyHeight()
	if line < m.yOff || line >= m.yOff+h {
		m.yOff = line - h/3
		m.clampY()
	}
	m.dcur = line
	m.clampCursorToView()
	// Horizontal: ensure the match column is visible.
	fv := m.current()
	if fv == nil {
		return
	}
	mt := m.matches[m.curMatch]
	col := displayWidth(fv.texts[m.display[mt.line].idx][:mt.start])
	cw := m.contentWidth(fv)
	if col < m.xOff || col >= m.xOff+cw-4 {
		m.xOff = max(0, col-cw/3)
	}
}

// countAllMatches recounts matches in every file for the current query and
// view, so the status bar can show "x of y in z files".
func (m *model) countAllMatches() {
	m.fileMatches, m.totalMatches, m.matchFiles = nil, 0, 0
	if m.re == nil {
		return
	}
	m.loadAll()
	m.fileMatches = make([]int, len(m.files))
	for i := range m.files {
		var n int
		if i == m.selFile {
			n = len(m.matches)
		} else {
			fv := m.load(i)
			n = len(m.findMatches(fv, m.buildDisplay(fv)))
		}
		m.fileMatches[i] = n
		m.totalMatches += n
		if n > 0 {
			m.matchFiles++
		}
	}
}

// globalMatchIndex returns the 1-based position of the current match among
// all matches, or 0 if the current file has none.
func (m *model) globalMatchIndex() int {
	if m.selFile < 0 || m.selFile >= len(m.fileMatches) || m.curMatch < 0 || m.curMatch >= len(m.matches) {
		return 0
	}
	n := 0
	for i := 0; i < m.selFile; i++ {
		n += m.fileMatches[i]
	}
	return n + m.curMatch + 1
}

// nextMatch moves to the next (dir=1) or previous (dir=-1) match, continuing
// into other files when the current file is exhausted and wrapping at the ends.
func (m *model) nextMatch(dir int) {
	if m.re == nil {
		m.message = "no search (press /)"
		return
	}
	if m.totalMatches == 0 {
		m.message = fmt.Sprintf("pattern not found: %s", m.query)
		return
	}
	if n := len(m.matches); n > 0 {
		next := m.curMatch + dir
		if m.curMatch < 0 && dir < 0 {
			next = n - 1
		}
		if next >= 0 && next < n {
			m.curMatch = next
			m.scrollToMatch()
			return
		}
	}
	nf := len(m.files)
	start := max(m.selFile, 0)
	for step := 1; step <= nf; step++ {
		fi := ((start+dir*step)%nf + nf) % nf
		if m.fileMatches[fi] == 0 {
			continue
		}
		if (dir > 0 && fi <= start) || (dir < 0 && fi >= start) {
			m.message = "search wrapped"
		}
		m.selectFile(fi)
		if dir > 0 {
			m.curMatch = 0
		} else {
			m.curMatch = len(m.matches) - 1
		}
		m.scrollToMatch()
		return
	}
}

func (m *model) startSearch(q string) {
	m.query = q
	m.re = compileQuery(q)
	m.recomputeMatches()
	m.countAllMatches()
	m.curMatch = 0
	if m.re == nil {
		return
	}
	// Prefer the first match at/after the viewport top.
	for i, mt := range m.matches {
		if mt.line >= m.yOff {
			m.curMatch = i
			m.scrollToMatch()
			return
		}
	}
	if len(m.matches) > 0 {
		m.scrollToMatch()
		return
	}
	m.curMatch = -1
	m.nextMatch(1)
}

func (m *model) clearSearch() {
	m.query, m.re, m.matches = "", nil, nil
	m.fileMatches, m.totalMatches, m.matchFiles = nil, 0, 0
}

// jumpChange scrolls to the next/previous block of changes.
func (m *model) jumpChange(dir int) {
	fv := m.current()
	if fv == nil || fv.diff == nil {
		return
	}
	isChange := func(i int) bool {
		d := m.display[i]
		return d.idx >= 0 && fv.diff.Lines[d.idx].Kind != git.Context
	}
	cur := m.yOff + 2 // looking from a little below the top margin
	if dir > 0 {
		i := min(cur, len(m.display))
		for i < len(m.display) && isChange(i) { // skip the current block
			i++
		}
		for i < len(m.display) && !isChange(i) {
			i++
		}
		if i < len(m.display) {
			m.yOff = i - 2
		}
	} else {
		i := min(cur-1, len(m.display)-1)
		for i >= 0 && !isChange(i) {
			i--
		}
		for i > 0 && isChange(i-1) {
			i--
		}
		if i >= 0 {
			m.yOff = i - 2
		}
	}
	m.clampY()
	m.clampCursorToView()
}
