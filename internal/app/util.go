package app

import (
	"encoding/json"
	"errors"
	"os"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/search"
)

func jsonUnmarshal(b []byte, v any) error { return json.Unmarshal(b, v) }

// searchResultFor builds a result row for a jump target and its line text.
func searchResultFor(t resultTarget, line string) search.Result {
	end := t.endCol
	if end <= t.col {
		end = t.col
	}
	return search.Result{Path: t.abs, Line: t.line, Col: t.col, EndCol: end, Text: line}
}

func readFileLimited(path string) ([]byte, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if fi.Size() > 5<<20 {
		return nil, errors.New("file too large")
	}
	return os.ReadFile(path)
}

func posOf2(l, c int) buffer.Pos {
	if c < 0 {
		c = 0
	}
	return buffer.Pos{Line: l, Col: c}
}
