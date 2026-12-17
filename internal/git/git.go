// Package git runs the git program for the editor: status, contents of the
// last commit, blame, history and commits.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	readTime   = 20 * time.Second
	commitTime = 10 * time.Minute // hooks may run tests
	maxOutput  = 8 << 20
)

// Repo is a work tree.
type Repo struct {
	Top string // the top folder, spelled like the folder given to Open
	Dir string // the .git folder
}

// Open returns the repository that dir is in, or nil.
func Open(dir string) *Repo {
	r := &Repo{Top: dir}
	out, err := r.read(nil, "rev-parse", "--absolute-git-dir", "--is-inside-work-tree", "--show-prefix")
	if err != nil {
		return nil
	}
	l := strings.Split(string(out), "\n")
	if len(l) < 3 || l[1] != "true" {
		return nil
	}
	r.Dir = l[0]
	// Going up instead of asking for the top keeps symbolic links in dir.
	for range strings.Count(l[2], "/") {
		r.Top = filepath.Dir(r.Top)
	}
	return r
}

type limited struct {
	bytes.Buffer
	cut bool
}

func (l *limited) Write(p []byte) (int, error) {
	if room := maxOutput - l.Len(); len(p) > room {
		l.cut = true
		l.Buffer.Write(p[:max(0, room)])
		return len(p), nil
	}
	return l.Buffer.Write(p)
}

func (r *Repo) run(d time.Duration, stdin []byte, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", r.Top, "-c", "core.quotePath=false"}, args...)...)
	// Never take locks for reading, never wait for a password, and file
	// names are names, not patterns.
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "GIT_LITERAL_PATHSPECS=1", "GIT_EDITOR=true", "LC_ALL=C.UTF-8")
	cmd.Stdin = bytes.NewReader(stdin)
	cmd.WaitDelay = time.Second
	var out, errb limited
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	if ctx.Err() != nil {
		return nil, errors.New("git took too long")
	}
	if err != nil {
		s := strings.TrimSpace(errb.String())
		if o := strings.TrimSpace(out.String()); s == "" {
			s = o
		}
		if s == "" {
			s = err.Error()
		}
		return nil, errors.New(s)
	}
	return out.Bytes(), nil
}

func (r *Repo) read(stdin []byte, args ...string) ([]byte, error) {
	return r.run(readTime, stdin, append([]string{"-c", "core.fsmonitor=false"}, args...)...)
}

// Rel is the path of a file as git names it.
func (r *Repo) Rel(abs string) (string, bool) {
	rel, err := filepath.Rel(r.Top, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

// Abs is the opposite of Rel.
func (r *Repo) Abs(rel string) string { return filepath.Join(r.Top, filepath.FromSlash(rel)) }

// Kind says what happened to a file since the last commit.
type Kind byte

const (
	Modified  Kind = 'M'
	Added     Kind = 'A'
	Deleted   Kind = 'D'
	Untracked Kind = '?'
	Conflict  Kind = 'U'
)

func (k Kind) String() string {
	return map[Kind]string{Modified: "modified", Added: "new", Deleted: "deleted", Untracked: "not in Git", Conflict: "conflict"}[k]
}

// Status is the state of the work tree.
type Status struct {
	Branch string // "" when no branch is checked out
	Head   string // the commit, "" before the first one
	Files  map[string]Kind
}

// Status lists what changed since the last commit; keys are absolute paths.
func (r *Repo) Status() (Status, error) {
	out, err := r.read(nil, "status", "--porcelain=v2", "--branch", "-z", "--untracked-files=all", "--no-renames")
	if err != nil {
		return Status{}, err
	}
	return r.parseStatus(string(out)), nil
}

func (r *Repo) parseStatus(out string) Status {
	s := Status{Files: map[string]Kind{}}
	for _, l := range strings.Split(out, "\x00") {
		if l == "" {
			continue
		}
		switch l[0] {
		case '#':
			if v, ok := strings.CutPrefix(l, "# branch.oid "); ok && v != "(initial)" {
				s.Head = v
			} else if v, ok := strings.CutPrefix(l, "# branch.head "); ok && v != "(detached)" {
				s.Branch = v
			}
		case '?':
			s.Files[r.Abs(l[2:])] = Untracked
		case 'u':
			if f := strings.SplitN(l, " ", 11); len(f) == 11 {
				s.Files[r.Abs(f[10])] = Conflict
			}
		case '1':
			f := strings.SplitN(l, " ", 9)
			if len(f) != 9 || len(f[1]) != 2 {
				continue
			}
			k := Modified
			switch {
			case f[1][1] == 'D' || (f[1][0] == 'D' && f[1][1] == '.'):
				k = Deleted
			case f[1][0] == 'A':
				k = Added
			}
			if f[1] == "AD" {
				continue // staged and gone again
			}
			s.Files[r.Abs(f[8])] = k
		}
	}
	return s
}

// Show returns a file as it is in a commit, with plain line breaks.
func (r *Repo) Show(rev, abs string) (string, bool) {
	rel, ok := r.Rel(abs)
	if !ok {
		return "", false
	}
	out, err := r.read(nil, "cat-file", "blob", rev+":"+rel)
	if err != nil {
		return "", false
	}
	return strings.ReplaceAll(string(out), "\r\n", "\n"), true
}

// Commit records the given files as they are on disk. Other staged files
// stay staged.
func (r *Repo) Commit(files []string, message string) (string, error) {
	var paths []string
	for _, f := range files {
		if rel, ok := r.Rel(f); ok {
			paths = append(paths, rel)
		}
	}
	if len(paths) == 0 {
		return "", errors.New("no files to commit")
	}
	if strings.TrimSpace(message) == "" {
		return "", errors.New("no commit message")
	}
	if _, err := r.run(readTime, nil, append([]string{"add", "-A", "--"}, paths...)...); err != nil {
		return "", err
	}
	if _, err := r.run(commitTime, nil, append([]string{"commit", "--quiet", "-m", message, "--only", "--"}, paths...)...); err != nil {
		return "", err
	}
	out, err := r.read(nil, "rev-parse", "--short", "HEAD")
	return strings.TrimSpace(string(out)), err
}

// Entry is a commit in a history.
type Entry struct {
	Hash, Short, Author, Subject string
	Time                         time.Time
	Path                         string // the file's name then (file history)
}

// Log lists the newest commits, of one file when abs is not empty.
func (r *Repo) Log(abs string, n int) ([]Entry, error) {
	args := []string{"log", "-n", strconv.Itoa(n), "--format=%x1e%H%x1f%h%x1f%an%x1f%at%x1f%s"}
	if abs != "" {
		rel, ok := r.Rel(abs)
		if !ok {
			return nil, errors.New("the file is not in this repository")
		}
		args = append(args, "--name-only", "--follow", "--", rel)
	}
	out, err := r.read(nil, args...)
	if err != nil {
		return nil, err
	}
	var es []Entry
	for _, rec := range strings.Split(string(out), "\x1e")[1:] {
		head, rest, _ := strings.Cut(rec, "\n")
		f := strings.SplitN(head, "\x1f", 5)
		if len(f) != 5 {
			continue
		}
		at, _ := strconv.ParseInt(f[3], 10, 64)
		es = append(es, Entry{f[0], f[1], f[2], f[4], time.Unix(at, 0), strings.TrimSpace(rest)})
	}
	return es, nil
}

// Patch returns the message and changes of a commit, of one file when path
// (relative to Top) is not empty.
func (r *Repo) Patch(hash, path string) (string, error) {
	args := []string{"show", "--no-color", "--no-ext-diff", "--no-textconv", "-m", "--first-parent", "--format=%an, %ad%n%n%B", "--date=format:%d %b %Y %H:%M", hash, "--"}
	if path != "" {
		args = append(args, path)
	}
	out, err := r.read(nil, args...)
	return string(out), err
}

// BlameLine says which commit a line comes from.
type BlameLine struct {
	Hash, Author, Subject string // Hash is "" for lines not committed yet
	Time                  time.Time
}

// Blame annotates text, the current content of a file.
func (r *Repo) Blame(abs, text string) ([]BlameLine, error) {
	rel, ok := r.Rel(abs)
	if !ok {
		return nil, errors.New("the file is not in this repository")
	}
	out, err := r.read([]byte(text), "blame", "--porcelain", "--contents", "-", "--", rel)
	if err != nil {
		return nil, err
	}
	return parseBlame(string(out))
}

func parseBlame(out string) ([]BlameLine, error) {
	known := map[string]*BlameLine{}
	var lines []BlameLine
	var cur *BlameLine
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "\t") {
			if cur == nil {
				return nil, fmt.Errorf("unexpected answer from git blame")
			}
			lines = append(lines, *cur)
			cur = nil
			continue
		}
		key, val, _ := strings.Cut(l, " ")
		if cur == nil {
			if key == "" {
				continue
			}
			if cur = known[key]; cur == nil {
				cur = &BlameLine{Hash: key}
				if strings.Trim(key, "0") == "" {
					cur.Hash = ""
				}
				known[key] = cur
			}
			continue
		}
		switch key {
		case "author":
			cur.Author = val
		case "author-time":
			at, _ := strconv.ParseInt(val, 10, 64)
			cur.Time = time.Unix(at, 0)
		case "summary":
			cur.Subject = val
		}
	}
	return lines, nil
}
