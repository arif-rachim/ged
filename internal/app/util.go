package app

import (
	"encoding/json"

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
