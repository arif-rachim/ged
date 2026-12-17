// Package walk lists project files, skipping ignored directories and
// anything matched by .gitignore files.
package walk

import (
	"bufio"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/arif-rachim/ged/internal/lang"
)

// rule is one compiled .gitignore line.
type rule struct {
	re      *regexp.Regexp
	negate  bool
	dirOnly bool
}

// ignoreSet holds the rules of one .gitignore, relative to its directory.
type ignoreSet struct {
	base  string // directory containing the .gitignore (absolute)
	rules []rule
}

func loadIgnore(dir string) *ignoreSet {
	f, err := os.Open(filepath.Join(dir, ".gitignore"))
	if err != nil {
		return nil
	}
	defer f.Close()
	set := &ignoreSet{base: dir}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if r, ok := compileRule(sc.Text()); ok {
			set.rules = append(set.rules, r)
		}
	}
	return set
}

// compileRule turns a gitignore pattern into a regexp over slash paths
// relative to the .gitignore directory.
func compileRule(line string) (rule, bool) {
	line = strings.TrimRight(line, " \t\r")
	if line == "" || strings.HasPrefix(line, "#") {
		return rule{}, false
	}
	r := rule{}
	if strings.HasPrefix(line, "!") {
		r.negate = true
		line = line[1:]
	}
	line = strings.TrimPrefix(line, "\\")
	if strings.HasSuffix(line, "/") {
		r.dirOnly = true
		line = strings.TrimSuffix(line, "/")
	}
	anchored := strings.Contains(line, "/")
	line = strings.TrimPrefix(line, "/")
	var sb strings.Builder
	sb.WriteString("^")
	if !anchored {
		sb.WriteString("(?:.*/)?")
	}
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch c {
		case '*':
			if i+1 < len(line) && line[i+1] == '*' {
				// "**/" matches zero or more directories; "/**" everything inside.
				if i+2 < len(line) && line[i+2] == '/' {
					sb.WriteString("(?:.*/)?")
					i += 2
				} else {
					sb.WriteString(".*")
					i++
				}
			} else {
				sb.WriteString("[^/]*")
			}
		case '?':
			sb.WriteString("[^/]")
		case '[':
			j := strings.IndexByte(line[i:], ']')
			if j < 0 {
				sb.WriteString(`\[`)
			} else {
				cls := line[i+1 : i+j]
				if strings.HasPrefix(cls, "!") {
					cls = "^" + cls[1:]
				}
				sb.WriteString("[" + cls + "]")
				i += j
			}
		default:
			sb.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	sb.WriteString("(?:/.*)?$")
	re, err := regexp.Compile(sb.String())
	if err != nil {
		return rule{}, false
	}
	r.re = re
	return r, true
}

// Matcher decides whether a path is ignored.
type Matcher struct {
	sets []*ignoreSet
	dirs map[string]bool
	// keepEnv lets .env files through although .gitignore names them.
	keepEnv bool
}

// NewMatcher returns a matcher that skips the named directories anywhere
// in the tree.
func NewMatcher(ignoreDirs []string) *Matcher {
	m := &Matcher{dirs: map[string]bool{}}
	for _, d := range ignoreDirs {
		m.dirs[d] = true
	}
	return m
}

// Ignored reports whether path (absolute) is ignored by the loaded
// .gitignore files. Later (deeper) files win; negations re-include.
func (m *Matcher) Ignored(path string, isDir bool) bool {
	if isDir && m.dirs[filepath.Base(path)] {
		return true
	}
	if m.keepEnv && !isDir && lang.Detect(path, "") == lang.Env {
		return false
	}
	ignored := false
	for _, s := range m.sets {
		rel, err := filepath.Rel(s.base, path)
		if err != nil || strings.HasPrefix(rel, "..") {
			continue
		}
		rel = filepath.ToSlash(rel)
		for _, r := range s.rules {
			if r.dirOnly && !isDir {
				// "dir/" still matches files inside dir.
				if !r.re.MatchString(rel) || !strings.Contains(rel, "/") {
					continue
				}
			}
			if r.re.MatchString(rel) {
				ignored = !r.negate
			}
		}
	}
	return ignored
}

// Walk calls fn for every non-ignored regular file under root.
func Walk(root string, ignoreDirs []string, fn func(path string) error) error {
	return rootMatcher(root, ignoreDirs).walk(root, fn)
}

// WalkOpenable is Walk plus .env files that .gitignore names: they are
// usually ignored by git but still edited by hand. Project search uses Walk,
// so their secrets stay out of results and out of replace in files.
func WalkOpenable(root string, ignoreDirs []string, fn func(path string) error) error {
	m := rootMatcher(root, ignoreDirs)
	m.keepEnv = true
	return m.walk(root, fn)
}

// rootMatcher returns a matcher holding the .gitignore files above root
// (up to the repository top), so a sub-folder opened as root still
// honours the repo's rules.
func rootMatcher(root string, ignoreDirs []string) *Matcher {
	m := NewMatcher(ignoreDirs)
	// Load .gitignore files from the root up to the repository top so a
	// sub-folder opened as root still honours the repo's rules.
	var parents []string
	for d := filepath.Dir(root); ; d = filepath.Dir(d) {
		parents = append([]string{d}, parents...)
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil || d == filepath.Dir(d) {
			break
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
		for _, p := range parents {
			if s := loadIgnore(p); s != nil {
				m.sets = append(m.sets, s)
			}
		}
	}
	return m
}

// Entry is one item of a directory listing.
type Entry struct {
	Name  string
	Path  string // absolute
	IsDir bool
}

// ReadDir lists dir (root or a folder inside it) with the same rules as
// WalkOpenable: ignored directories and .gitignore matches are left out,
// except .env files. Folders
// come first, then files, each sorted case-insensitively.
func ReadDir(root, dir string, ignoreDirs []string) ([]Entry, error) {
	m := rootMatcher(root, ignoreDirs)
	m.keepEnv = true
	rel, err := filepath.Rel(root, dir)
	if err != nil || strings.HasPrefix(rel, "..") {
		rel = "."
		dir = root
	}
	// .gitignore files from root down to dir.
	cur := root
	if s := loadIgnore(cur); s != nil {
		m.sets = append(m.sets, s)
	}
	if rel != "." {
		for _, part := range strings.Split(rel, string(filepath.Separator)) {
			cur = filepath.Join(cur, part)
			if s := loadIgnore(cur); s != nil {
				m.sets = append(m.sets, s)
			}
		}
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, e := range ents {
		p := filepath.Join(dir, e.Name())
		isDir := e.IsDir()
		if e.Type()&fs.ModeSymlink != 0 {
			if st, err := os.Stat(p); err == nil && st.IsDir() {
				isDir = true
			}
		} else if !isDir && e.Type()&fs.ModeType != 0 {
			continue
		}
		if m.Ignored(p, isDir) {
			continue
		}
		out = append(out, Entry{Name: e.Name(), Path: p, IsDir: isDir})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		a, b := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if a != b {
			return a < b
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func (m *Matcher) walk(dir string, fn func(string) error) error {
	n := len(m.sets)
	if s := loadIgnore(dir); s != nil {
		m.sets = append(m.sets, s)
	}
	defer func() { m.sets = m.sets[:n] }()
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	for _, e := range ents {
		p := filepath.Join(dir, e.Name())
		if e.IsDir() {
			if m.Ignored(p, true) {
				continue
			}
			if err := m.walk(p, fn); err != nil {
				return err
			}
			continue
		}
		if e.Type()&fs.ModeType != 0 && e.Type()&fs.ModeSymlink == 0 {
			continue
		}
		if m.Ignored(p, false) {
			continue
		}
		if err := fn(p); err != nil {
			return err
		}
	}
	return nil
}

// IsBinary reports whether data looks binary (NUL in the first 8 KiB).
func IsBinary(data []byte) bool {
	n := len(data)
	if n > 8192 {
		n = 8192
	}
	for _, b := range data[:n] {
		if b == 0 {
			return true
		}
	}
	return false
}

// MatchMask reports whether name matches a comma-separated mask such as
// "*.ts,*.tsx". An empty mask matches everything; "!*.test.ts" excludes.
func MatchMask(mask, name string) bool {
	mask = strings.TrimSpace(mask)
	if mask == "" {
		return true
	}
	base := filepath.Base(name)
	matched, hasInclude := false, false
	for _, g := range strings.Split(mask, ",") {
		g = strings.TrimSpace(g)
		if g == "" {
			continue
		}
		if strings.HasPrefix(g, "!") {
			if ok, _ := filepath.Match(g[1:], base); ok {
				return false
			}
			continue
		}
		hasInclude = true
		if ok, _ := filepath.Match(g, base); ok {
			matched = true
		}
	}
	return matched || !hasInclude
}
