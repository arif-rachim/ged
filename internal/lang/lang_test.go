package lang

import "testing"

func TestDetect(t *testing.T) {
	cases := []struct {
		path, first string
		want        *Language
	}{
		{"a/b/app.tsx", "", TSX},
		{"x.mjs", "", JavaScript},
		{"tsconfig.json", "", JSONC},
		{"go.mod", "", GoMod},
		{"main.go", "", Go},
		{"script", "#!/usr/bin/env python3", Python},
		{"run", "#!/bin/bash", Bash},
		{".bashrc", "", Bash},
		{"README.md", "", Markdown},
		{"ci.YML", "", YAML},
		{"pom.xml", "", XML},
		{"logo.svg", "", XML},
		{".env", "", Env},
		{"a/.env.local", "", Env},
		{"prod.env", "", Env},
		{".envrc", "", Bash},
		{".environment", "", Text},
		{"x.unknown", "", Text},
	}
	for _, c := range cases {
		if got := Detect(c.path, c.first); got != c.want {
			t.Errorf("%s: got %s want %s", c.path, got.ID, c.want.ID)
		}
	}
}

func TestDetectIndent(t *testing.T) {
	if ind := DetectIndent(Go, nil); !ind.UseTabs {
		t.Error("go should default to tabs")
	}
	if ind := DetectIndent(Python, nil); ind.UseTabs || ind.TabWidth != 4 {
		t.Errorf("python default %+v", ind)
	}
	ind := DetectIndent(TypeScript, []string{"function x() {", "    if (a) {", "        b()", "    }", "}"})
	if ind.UseTabs || ind.TabWidth != 4 {
		t.Errorf("ts with 4 spaces: %+v", ind)
	}
	ind = DetectIndent(JavaScript, []string{"a {", "\tb", "\tc", "}"})
	if !ind.UseTabs {
		t.Errorf("js with tabs: %+v", ind)
	}
	ind = DetectIndent(YAML, []string{"a:", "\tb: 1"})
	if ind.UseTabs {
		t.Error("yaml must never use tabs")
	}
}
