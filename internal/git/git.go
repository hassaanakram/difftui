// Package git wraps the git CLI to produce file lists and per-file diffs for
// the comparison modes difftui supports.
package git

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// emptyTree is git's well-known hash of the empty tree, used when asking for
// more commits than the history contains.
const emptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

// Mode selects what is being compared.
type Mode int

const (
	ModeBase    Mode = iota // merge-base with base branch -> working tree
	ModeCommits             // HEAD~N -> HEAD
	ModePush                // upstream -> working tree (what you'd push, plus uncommitted)
	ModeWorking             // HEAD -> working tree (uncommitted only)
	modeCount
)

func (m Mode) String() string {
	switch m {
	case ModeBase:
		return "base"
	case ModeCommits:
		return "commits"
	case ModePush:
		return "push"
	case ModeWorking:
		return "uncommitted"
	}
	return "?"
}

// Next cycles to the next mode.
func (m Mode) Next() Mode { return (m + 1) % modeCount }

// Repo is a git working tree.
type Repo struct {
	Root string
}

// Open finds the repository containing dir.
func Open(dir string) (*Repo, error) {
	out, err := run(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, fmt.Errorf("not a git repository: %w", err)
	}
	return &Repo{Root: strings.TrimSpace(out)}, nil
}

func run(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return stdout.String(), errors.New(msg)
	}
	return stdout.String(), nil
}

func (r *Repo) git(args ...string) (string, error) { return run(r.Root, args...) }

func (r *Repo) revExists(rev string) bool {
	_, err := r.git("rev-parse", "--verify", "--quiet", rev+"^{commit}")
	return err == nil
}

// CurrentBranch returns the checked-out branch name, or "" when detached.
func (r *Repo) CurrentBranch() string {
	out, err := r.git("symbolic-ref", "--quiet", "--short", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// DetectBase guesses the repository's base branch.
func (r *Repo) DetectBase() string {
	if out, err := r.git("symbolic-ref", "--quiet", "--short", "refs/remotes/origin/HEAD"); err == nil {
		if b := strings.TrimSpace(out); b != "" {
			return b
		}
	}
	for _, c := range []string{"origin/main", "origin/master", "main", "master", "origin/develop", "develop"} {
		if r.revExists(c) {
			return c
		}
	}
	return ""
}

// Upstream returns the ref the current branch pushes to / tracks.
func (r *Repo) Upstream() (string, error) {
	if out, err := r.git("rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}"); err == nil {
		if u := strings.TrimSpace(out); u != "" {
			return u, nil
		}
	}
	b := r.CurrentBranch()
	if b == "" {
		return "", errors.New("HEAD is detached and has no upstream")
	}
	if r.revExists("origin/" + b) {
		return "origin/" + b, nil
	}
	return "", fmt.Errorf("branch %q has no upstream and origin/%s does not exist", b, b)
}

// Spec is a resolved comparison: diff From against To ("" = working tree).
type Spec struct {
	Mode        Mode
	From        string // commit-ish
	To          string // commit-ish, or "" for working tree
	Description string
	Untracked   bool // include untracked files as additions
}

// Options configures Resolve.
type Options struct {
	Base    string
	Commits int
}

// Resolve turns a mode into a concrete Spec.
func (r *Repo) Resolve(mode Mode, opt Options) (Spec, error) {
	short := func(rev string) string {
		out, err := r.git("rev-parse", "--short", rev)
		if err != nil {
			return rev
		}
		return strings.TrimSpace(out)
	}
	switch mode {
	case ModeBase:
		base := opt.Base
		if base == "" {
			base = r.DetectBase()
		}
		if base == "" {
			return Spec{}, errors.New("could not detect a base branch (use --base)")
		}
		mb, err := r.git("merge-base", base, "HEAD")
		if err != nil {
			return Spec{}, fmt.Errorf("merge-base with %s: %w", base, err)
		}
		mb = strings.TrimSpace(mb)
		return Spec{Mode: mode, From: mb, Untracked: true,
			Description: fmt.Sprintf("%s (merge-base %s) → working tree", base, short(mb))}, nil
	case ModeCommits:
		n := max(opt.Commits, 1)
		from := fmt.Sprintf("HEAD~%d", n)
		if !r.revExists(from) {
			from = emptyTree
		}
		desc := fmt.Sprintf("last %d commit", n)
		if n > 1 {
			desc += "s"
		}
		desc += fmt.Sprintf(" (HEAD~%d → HEAD)", n)
		return Spec{Mode: mode, From: from, To: "HEAD", Description: desc}, nil
	case ModePush:
		up, err := r.Upstream()
		if err != nil {
			return Spec{}, err
		}
		return Spec{Mode: mode, From: up, Untracked: true,
			Description: fmt.Sprintf("%s → working tree (unpushed + uncommitted)", up)}, nil
	case ModeWorking:
		from := "HEAD"
		if !r.revExists("HEAD") {
			from = emptyTree
		}
		return Spec{Mode: mode, From: from, Untracked: true, Description: "HEAD → working tree (uncommitted)"}, nil
	}
	return Spec{}, fmt.Errorf("unknown mode %d", mode)
}

func (s Spec) revArgs() []string {
	if s.To == "" {
		return []string{s.From}
	}
	return []string{s.From, s.To}
}

// File is a changed file.
type File struct {
	Path    string // new path (or old path when deleted)
	OldPath string // set for renames/copies
	Status  byte   // A, M, D, R, C, T, U, ? (untracked)
	Added   int
	Deleted int
	Binary  bool
}

// Dir returns the file's parent directory ("" for repo root).
func (f File) Dir() string {
	d := filepath.Dir(f.Path)
	if d == "." {
		return ""
	}
	return d
}

var baseDiffArgs = []string{"-c", "core.quotepath=off", "diff", "--no-color", "--no-ext-diff", "--find-renames"}

// Files lists the files changed by spec.
func (r *Repo) Files(spec Spec) ([]File, error) {
	args := append(append([]string{}, baseDiffArgs...), "--name-status", "-z")
	args = append(append(args, spec.revArgs()...), "--")
	out, err := r.git(args...)
	if err != nil {
		return nil, err
	}
	var files []File
	idx := map[string]int{}
	parts := strings.Split(out, "\x00")
	for i := 0; i < len(parts); i++ {
		st := parts[i]
		if st == "" {
			continue
		}
		f := File{Status: st[0]}
		if (f.Status == 'R' || f.Status == 'C') && i+2 < len(parts) {
			f.OldPath, f.Path = parts[i+1], parts[i+2]
			i += 2
		} else if i+1 < len(parts) {
			f.Path = parts[i+1]
			i++
		}
		idx[f.Path] = len(files)
		files = append(files, f)
	}

	// Line counts.
	args = append(append([]string{}, baseDiffArgs...), "--numstat", "-z")
	args = append(append(args, spec.revArgs()...), "--")
	if out, err := r.git(args...); err == nil {
		parts := strings.Split(out, "\x00")
		for i := 0; i < len(parts); i++ {
			fields := strings.SplitN(parts[i], "\t", 3)
			if len(fields) < 3 {
				continue
			}
			path := fields[2]
			if path == "" && i+2 < len(parts) { // rename: path follows as old\0new
				path = parts[i+2]
				i += 2
			}
			j, ok := idx[path]
			if !ok {
				continue
			}
			if fields[0] == "-" {
				files[j].Binary = true
				continue
			}
			files[j].Added, _ = strconv.Atoi(fields[0])
			files[j].Deleted, _ = strconv.Atoi(fields[1])
		}
	}

	if spec.Untracked {
		out, err := r.git("-c", "core.quotepath=off", "ls-files", "--others", "--exclude-standard", "-z")
		if err == nil {
			for _, p := range strings.Split(out, "\x00") {
				if p == "" {
					continue
				}
				if _, dup := idx[p]; dup {
					continue
				}
				f := File{Path: p, Status: '?'}
				if data, err := os.ReadFile(filepath.Join(r.Root, p)); err == nil {
					if isBinary(data) {
						f.Binary = true
					} else {
						f.Added = countLines(data)
					}
				}
				files = append(files, f)
			}
		}
	}
	return files, nil
}

// fullContext asks git for the whole file as a single hunk.
const fullContext = "-U100000000"

// Diff returns the parsed diff of a single file with the entire file as
// context, so callers can render either the full file or just the hunks.
func (r *Repo) Diff(spec Spec, f File) (*FileDiff, error) {
	if f.Status == '?' {
		data, err := os.ReadFile(filepath.Join(r.Root, f.Path))
		if err != nil {
			return nil, err
		}
		if isBinary(data) {
			return &FileDiff{Binary: true}, nil
		}
		return newFileDiff(data), nil
	}
	args := append(append([]string{}, baseDiffArgs...), fullContext)
	args = append(append(args, spec.revArgs()...), "--")
	if f.OldPath != "" {
		args = append(args, f.OldPath)
	}
	args = append(args, f.Path)
	out, err := r.git(args...)
	if err != nil {
		return nil, err
	}
	return ParseDiff(out), nil
}

func isBinary(data []byte) bool {
	n := min(len(data), 8000)
	return bytes.IndexByte(data[:n], 0) >= 0
}

func countLines(data []byte) int {
	if len(data) == 0 {
		return 0
	}
	n := bytes.Count(data, []byte{'\n'})
	if data[len(data)-1] != '\n' {
		n++
	}
	return n
}
