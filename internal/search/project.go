package search

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/arif-rachim/ged/internal/walk"
)

// ProjectOptions configure find in files.
type ProjectOptions struct {
	Options
	Mask       string   // "*.ts,*.tsx"
	IgnoreDirs []string // skipped directory names
	MaxResults int      // 0 = 10000
	NoRipgrep  bool     // force the Go fallback
}

// Result is one match in a file.
type Result struct {
	Path    string // absolute
	Line    int    // zero-based
	Col     int    // rune column of the match start
	EndCol  int    // rune column of the match end (same line)
	Text    string // the whole line
	ColByte int    // byte offset of the match in Text
	EndByte int
}

// ErrTooMany is returned with the first MaxResults results.
var ErrTooMany = errors.New("too many results")

// Project searches root. It uses ripgrep when available and falls back to a
// Go walker that honours .gitignore.
func Project(ctx context.Context, root, query string, o ProjectOptions) ([]Result, error) {
	if query == "" {
		return nil, nil
	}
	if o.MaxResults == 0 {
		o.MaxResults = 10000
	}
	if _, err := Compile(query, o.Options); err != nil {
		return nil, err
	}
	var res []Result
	var err error
	if rg, lerr := exec.LookPath("rg"); lerr == nil && !o.NoRipgrep {
		res, err = ripgrep(ctx, rg, root, query, o)
	} else {
		res, err = goSearch(ctx, root, query, o)
	}
	sort.SliceStable(res, func(i, j int) bool {
		if res[i].Path != res[j].Path {
			return res[i].Path < res[j].Path
		}
		if res[i].Line != res[j].Line {
			return res[i].Line < res[j].Line
		}
		return res[i].Col < res[j].Col
	})
	return res, err
}

func runeCol(s string, b int) int {
	if b > len(s) {
		b = len(s)
	}
	return utf8.RuneCountInString(s[:b])
}

func goSearch(ctx context.Context, root, query string, o ProjectOptions) ([]Result, error) {
	re, err := Compile(query, o.Options)
	if err != nil {
		return nil, err
	}
	var out []Result
	err = walk.Walk(root, o.IgnoreDirs, func(p string) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !walk.MatchMask(o.Mask, p) {
			return nil
		}
		fi, err := os.Stat(p)
		if err != nil || fi.Size() > 20<<20 {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil || walk.IsBinary(data) {
			return nil
		}
		li := NewLineIndex(string(data))
		for _, loc := range re.FindAllStringIndex(string(data), -1) {
			if loc[1] <= loc[0] {
				continue
			}
			line, _ := li.Pos(loc[0])
			text := li.Line(line)
			start := loc[0] - li.starts[line]
			end := loc[1] - li.starts[line]
			if end > len(text) {
				end = len(text)
			}
			out = append(out, Result{Path: p, Line: line, Col: runeCol(text, start), EndCol: runeCol(text, end), Text: text, ColByte: start, EndByte: end})
			if len(out) >= o.MaxResults {
				return ErrTooMany
			}
		}
		return nil
	})
	return out, err
}

type rgMessage struct {
	Type string `json:"type"`
	Data struct {
		Path       struct{ Text string } `json:"path"`
		Lines      struct{ Text string } `json:"lines"`
		LineNumber int                   `json:"line_number"`
		Submatches []struct {
			Start int `json:"start"`
			End   int `json:"end"`
		} `json:"submatches"`
	} `json:"data"`
}

func ripgrep(ctx context.Context, rg, root, query string, o ProjectOptions) ([]Result, error) {
	args := []string{"--json", "--no-messages", "--hidden", "--max-filesize", "20M"}
	if !o.CaseSensitive {
		args = append(args, "-i")
	} else {
		args = append(args, "-s")
	}
	if !o.Regex {
		args = append(args, "-F")
	}
	if o.WholeWord {
		args = append(args, "-w")
	}
	if strings.Contains(query, "\n") || (o.Regex && strings.Contains(query, `\n`)) {
		args = append(args, "-U")
	}
	for _, d := range o.IgnoreDirs {
		args = append(args, "-g", "!"+d+"/")
	}
	for _, g := range strings.Split(o.Mask, ",") {
		if g = strings.TrimSpace(g); g != "" {
			args = append(args, "-g", g)
		}
	}
	args = append(args, "-e", query, "--", ".")
	cmd := exec.CommandContext(ctx, rg, args...)
	cmd.Dir = root
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	var out []Result
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	var tooMany bool
	for sc.Scan() {
		var msg rgMessage
		if json.Unmarshal(sc.Bytes(), &msg) != nil || msg.Type != "match" {
			continue
		}
		text := strings.TrimRight(msg.Data.Lines.Text, "\r\n")
		if i := strings.IndexByte(text, '\n'); i >= 0 {
			text = text[:i] // multi-line match: show the first line
		}
		p := msg.Data.Path.Text
		if !filepath.IsAbs(p) {
			p = filepath.Join(root, p)
		}
		for _, sm := range msg.Data.Submatches {
			end := sm.End
			if end > len(text) {
				end = len(text)
			}
			out = append(out, Result{Path: p, Line: msg.Data.LineNumber - 1, Col: runeCol(text, sm.Start), EndCol: runeCol(text, end), Text: text, ColByte: sm.Start, EndByte: end})
		}
		if len(out) >= o.MaxResults {
			tooMany = true
			break
		}
	}
	if tooMany {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return out, ErrTooMany
	}
	err = cmd.Wait()
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() == 1 {
		err = nil // no matches
	}
	if ctx.Err() != nil {
		return out, ctx.Err()
	}
	return out, err
}

// ---- replace in files -------------------------------------------------------

// FileChange is a planned replacement in one file.
type FileChange struct {
	Path  string
	Old   string
	New   string
	Count int
}

// PlanReplace computes the new content of every file in paths. read
// returns the current text of a file (from an open buffer or disk).
func PlanReplace(paths []string, query, repl string, o Options, read func(string) (string, error)) ([]FileChange, error) {
	var out []FileChange
	seen := map[string]bool{}
	for _, p := range paths {
		if seen[p] {
			continue
		}
		seen[p] = true
		old, err := read(p)
		if err != nil {
			return nil, err
		}
		nw, n, err := ReplaceAll(old, query, repl, o)
		if err != nil {
			return nil, err
		}
		if n > 0 && nw != old {
			out = append(out, FileChange{Path: p, Old: old, New: nw, Count: n})
		}
	}
	return out, nil
}
