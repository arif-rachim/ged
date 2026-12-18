package symbols

import (
	"encoding/gob"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/arif-rachim/ged/internal/lang"
	"github.com/arif-rachim/ged/internal/walk"
)

// scannable lists the languages with a tag scanner.
var scannable = map[string]bool{
	"javascript": true, "javascriptreact": true, "typescript": true, "typescriptreact": true,
	"python": true, "go": true, "bash": true, "markdown": true, "yaml": true,
}

// LangOf returns the ged language ID of path.
func LangOf(path string) string { return lang.Detect(path, "").ID }

// IsLibrary reports third-party code paths.
func IsLibrary(path string) bool {
	p := filepath.ToSlash(path)
	for _, s := range []string{"/node_modules/", "/vendor/", "/.venv/", "/site-packages/", "/venv/"} {
		if strings.Contains(p, s) {
			return true
		}
	}
	return false
}

type entry struct {
	ModTime time.Time
	Syms    []Symbol
	lower   []string
}

// Index is an in-memory symbol and file index of a project.
type Index struct {
	Root       string
	IgnoreDirs []string
	CacheFile  string // optional gob cache (e.g. <root>/.ged/index)

	mu    sync.RWMutex
	files map[string]*entry // only scannable files
	paths []string          // every project file, sorted
	done  int
	total int
	ready bool
}

// NewIndex creates an empty index.
func NewIndex(root string, ignoreDirs []string, cacheFile string) *Index {
	return &Index{Root: root, IgnoreDirs: ignoreDirs, CacheFile: cacheFile, files: map[string]*entry{}}
}

// Progress returns (files scanned, files to scan, finished).
func (ix *Index) Progress() (int, int, bool) {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	return ix.done, ix.total, ix.ready
}

// Build walks the project and scans every supported file. Files whose
// mtime matches the cache are not re-read. dirs (may be nil) receives every
// directory visited, for file watching. Safe to call from a goroutine;
// searches work while it runs.
func (ix *Index) Build(progress func(done, total int), dirs func(string)) {
	cache := ix.loadCache()
	var all []string
	seenDir := map[string]bool{}
	_ = walk.WalkOpenable(ix.Root, ix.IgnoreDirs, func(p string) error {
		all = append(all, p)
		if d := filepath.Dir(p); dirs != nil && !seenDir[d] {
			seenDir[d] = true
			dirs(d)
		}
		return nil
	})
	sort.Strings(all)
	var todo []string
	for _, p := range all {
		if scannable[LangOf(p)] {
			todo = append(todo, p)
		}
	}
	ix.mu.Lock()
	ix.paths = all
	ix.total = len(todo)
	ix.done = 0
	ix.mu.Unlock()
	last := time.Now()
	for i, p := range todo {
		fi, err := os.Stat(p)
		if err != nil || fi.Size() > 2<<20 {
			continue
		}
		if c, ok := cache[p]; ok && c.ModTime.Equal(fi.ModTime()) {
			ix.put(p, c.Syms, fi.ModTime())
		} else {
			ix.scanFile(p, fi.ModTime())
		}
		ix.mu.Lock()
		ix.done = i + 1
		ix.mu.Unlock()
		if progress != nil && time.Since(last) > 200*time.Millisecond {
			last = time.Now()
			progress(i+1, len(todo))
		}
	}
	ix.mu.Lock()
	ix.ready = true
	ix.mu.Unlock()
	if progress != nil {
		progress(len(todo), len(todo))
	}
	ix.saveCache()
}

func (ix *Index) scanFile(p string, mt time.Time) {
	data, err := os.ReadFile(p)
	if err != nil || walk.IsBinary(data) {
		return
	}
	ix.put(p, Scan(p, LangOf(p), strings.ReplaceAll(string(data), "\r\n", "\n")), mt)
}

func (ix *Index) put(p string, syms []Symbol, mt time.Time) {
	e := &entry{ModTime: mt, Syms: syms, lower: make([]string, len(syms))}
	for i, s := range syms {
		e.lower[i] = strings.ToLower(s.Name)
	}
	ix.mu.Lock()
	ix.files[p] = e
	ix.mu.Unlock()
}

// Update re-scans one file (or removes it when it no longer exists).
func (ix *Index) Update(p string) {
	fi, err := os.Stat(p)
	if err != nil {
		ix.mu.Lock()
		delete(ix.files, p)
		i := sort.SearchStrings(ix.paths, p)
		if i < len(ix.paths) && ix.paths[i] == p {
			ix.paths = append(ix.paths[:i], ix.paths[i+1:]...)
		}
		ix.mu.Unlock()
		return
	}
	ix.mu.Lock()
	i := sort.SearchStrings(ix.paths, p)
	if i >= len(ix.paths) || ix.paths[i] != p {
		ix.paths = append(ix.paths, "")
		copy(ix.paths[i+1:], ix.paths[i:])
		ix.paths[i] = p
	}
	ix.mu.Unlock()
	if scannable[LangOf(p)] {
		ix.scanFile(p, fi.ModTime())
	}
}

// SetText re-scans an open buffer's current text.
func (ix *Index) SetText(p, text string) {
	if scannable[LangOf(p)] {
		ix.put(p, Scan(p, LangOf(p), text), time.Time{})
	}
}

// FileSymbols returns the symbols of one file.
func (ix *Index) FileSymbols(p string) []Symbol {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	if e := ix.files[p]; e != nil {
		return append([]Symbol(nil), e.Syms...)
	}
	return nil
}

// Files returns every project file.
func (ix *Index) Files() []string {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	return ix.paths
}

// Lookup returns the symbols named exactly name.
func (ix *Index) Lookup(name string) []Symbol {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	var out []Symbol
	for _, e := range ix.files {
		for _, s := range e.Syms {
			if s.Name == name {
				out = append(out, s)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		return out[i].Line < out[j].Line
	})
	return out
}

// Hit is a matched symbol with its score.
type Hit struct {
	Symbol
	Score     int
	Positions []int
}

// Query narrows a search.
type Query struct {
	Text        string
	Kind        func(Kind) bool // nil = all kinds
	IncludeLibs bool
	// Boost adds to the score (open/recent files, current language...).
	Boost func(*Symbol) int
}

// subseq is a fast pre-check: every rune of q appears in s in order.
func subseq(q, s string) bool {
	i := 0
	for _, r := range s {
		if i < len(q) && rune(q[i]) == r {
			i++
		}
	}
	return i == len(q)
}

// Search returns the hits for q, best first.
func (ix *Index) Search(q Query) []Hit {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	text := q.Text
	nameQ := text
	if i := strings.LastIndex(text, "."); i >= 0 {
		nameQ = text[i+1:]
	}
	var pre strings.Builder
	ascii := true
	for _, r := range strings.ToLower(nameQ) {
		if r >= 0x80 {
			ascii = false
		}
		if !isSep(r) {
			pre.WriteRune(r)
		}
	}
	pq := pre.String()
	var hits []Hit
	for p, e := range ix.files {
		lib := IsLibrary(p)
		if lib && !q.IncludeLibs {
			continue
		}
		for i := range e.Syms {
			s := &e.Syms[i]
			if q.Kind != nil && !q.Kind(s.Kind) {
				continue
			}
			if ascii && pq != "" && !subseq(pq, e.lower[i]) {
				continue
			}
			m := MatchQualified(text, s.Name, s.Container)
			if m.Tier == TierNone {
				continue
			}
			score := m.Score
			if q.Boost != nil {
				score += q.Boost(s)
			}
			if lib {
				score -= 300
			}
			hits = append(hits, Hit{Symbol: *s, Score: score, Positions: m.Positions})
		}
	}
	SortHits(hits)
	return hits
}

// SortHits orders by score, then name, path and line.
func SortHits(h []Hit) {
	sort.SliceStable(h, func(i, j int) bool {
		if h[i].Score != h[j].Score {
			return h[i].Score > h[j].Score
		}
		if h[i].Name != h[j].Name {
			return h[i].Name < h[j].Name
		}
		if h[i].Path != h[j].Path {
			return h[i].Path < h[j].Path
		}
		return h[i].Line < h[j].Line
	})
}

// FileHit is a matched file path.
type FileHit struct {
	Path      string
	Score     int
	Positions []int // in the relative path
}

// SearchFiles fuzzy-matches file paths, weighting the file name higher.
func (ix *Index) SearchFiles(text string, includeLibs bool, boost func(string) int) []FileHit {
	files := ix.Files()
	var out []FileHit
	for _, p := range files {
		if !includeLibs && IsLibrary(p) {
			continue
		}
		rel, err := filepath.Rel(ix.Root, p)
		if err != nil {
			rel = p
		}
		rel = filepath.ToSlash(rel)
		base := filepath.Base(rel)
		bm := Match(text, base)
		pm := Match(text, rel)
		var h FileHit
		switch {
		case bm.Tier != TierNone && bm.Score+1000 >= pm.Score:
			off := len([]rune(rel)) - len([]rune(base))
			pos := make([]int, len(bm.Positions))
			for i, x := range bm.Positions {
				pos[i] = x + off
			}
			h = FileHit{Path: p, Score: bm.Score + 1000, Positions: pos}
		case pm.Tier != TierNone:
			h = FileHit{Path: p, Score: pm.Score, Positions: pm.Positions}
		default:
			continue
		}
		if boost != nil {
			h.Score += boost(p)
		}
		out = append(out, h)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Path < out[j].Path
	})
	return out
}

// ---- cache --------------------------------------------------------------

type cacheEntry struct {
	ModTime time.Time
	Syms    []Symbol
}

func (ix *Index) loadCache() map[string]cacheEntry {
	out := map[string]cacheEntry{}
	if ix.CacheFile == "" {
		return out
	}
	f, err := os.Open(ix.CacheFile)
	if err != nil {
		return out
	}
	defer f.Close()
	_ = gob.NewDecoder(f).Decode(&out)
	return out
}

func (ix *Index) saveCache() {
	if ix.CacheFile == "" {
		return
	}
	ix.mu.RLock()
	out := make(map[string]cacheEntry, len(ix.files))
	for p, e := range ix.files {
		if !e.ModTime.IsZero() {
			out[p] = cacheEntry{ModTime: e.ModTime, Syms: e.Syms}
		}
	}
	ix.mu.RUnlock()
	if err := os.MkdirAll(filepath.Dir(ix.CacheFile), 0o755); err != nil {
		return
	}
	// Git must not offer the cache for a commit.
	ignore := filepath.Join(filepath.Dir(ix.CacheFile), ".gitignore")
	if _, err := os.Stat(ignore); os.IsNotExist(err) {
		_ = os.WriteFile(ignore, []byte("*\n"), 0o644)
	}
	tmp := ix.CacheFile + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return
	}
	if gob.NewEncoder(f).Encode(out) != nil {
		f.Close()
		os.Remove(tmp)
		return
	}
	f.Close()
	_ = os.Rename(tmp, ix.CacheFile)
}
