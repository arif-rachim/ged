// Package lang detects a file's language and knows its indent rules.
package lang

import (
	"path/filepath"
	"strings"
)

// Language describes one supported language.
type Language struct {
	// ID is ged's own name, used in config ("typescript", "python", ...).
	ID string
	// Name is shown in the status bar.
	Name string
	// LSPID is the LSP languageId sent in didOpen.
	LSPID string
	// Lexer is the chroma lexer name.
	Lexer string
	// Indent defaults.
	TabWidth int
	UseTabs  bool
	// Server is the name of its language server ("typescript" for JS/TS,
	// etc.; see internal/langs). Empty for none.
	Server string
	// Comment starts a line comment ("//", "#"); empty for none.
	Comment string
	// Code: it has functions, variables and classes (word completion, text
	// usages).
	Code bool
	// ColonBlock: a line ending in ":" opens an indented block.
	ColonBlock bool
}

var (
	JavaScript = &Language{ID: "javascript", Name: "JavaScript", LSPID: "javascript", Lexer: "javascript", TabWidth: 2, Server: "typescript", Comment: "//", Code: true}
	JSX        = &Language{ID: "javascriptreact", Name: "JSX", LSPID: "javascriptreact", Lexer: "react", TabWidth: 2, Server: "typescript", Comment: "//", Code: true}
	TypeScript = &Language{ID: "typescript", Name: "TypeScript", LSPID: "typescript", Lexer: "typescript", TabWidth: 2, Server: "typescript", Comment: "//", Code: true}
	TSX        = &Language{ID: "typescriptreact", Name: "TSX", LSPID: "typescriptreact", Lexer: "tsx", TabWidth: 2, Server: "typescript", Comment: "//", Code: true}
	JSON       = &Language{ID: "json", Name: "JSON", LSPID: "json", Lexer: "json", TabWidth: 2, Server: "json"}
	JSONC      = &Language{ID: "jsonc", Name: "JSONC", LSPID: "jsonc", Lexer: "json", TabWidth: 2, Server: "json", Comment: "//"}
	Python     = &Language{ID: "python", Name: "Python", LSPID: "python", Lexer: "python", TabWidth: 4, Server: "python", Comment: "#", Code: true, ColonBlock: true}
	YAML       = &Language{ID: "yaml", Name: "YAML", LSPID: "yaml", Lexer: "yaml", TabWidth: 2, Server: "yaml", Comment: "#", ColonBlock: true}
	Go         = &Language{ID: "go", Name: "Go", LSPID: "go", Lexer: "go", TabWidth: 4, UseTabs: true, Server: "go", Comment: "//", Code: true}
	GoMod      = &Language{ID: "gomod", Name: "go.mod", LSPID: "go.mod", Lexer: "go", TabWidth: 4, UseTabs: true, Server: "go"}
	GoSum      = &Language{ID: "gosum", Name: "go.sum", LSPID: "go.sum", Lexer: "plaintext", TabWidth: 4, UseTabs: true}
	Bash       = &Language{ID: "bash", Name: "Bash", LSPID: "shellscript", Lexer: "bash", TabWidth: 2, Server: "bash", Comment: "#", Code: true}
	Markdown   = &Language{ID: "markdown", Name: "Markdown", LSPID: "markdown", Lexer: "markdown", TabWidth: 2, Server: "markdown"}
	CSS        = &Language{ID: "css", Name: "CSS", LSPID: "css", Lexer: "css", TabWidth: 2, Server: "css"}
	SCSS       = &Language{ID: "scss", Name: "SCSS", LSPID: "scss", Lexer: "scss", TabWidth: 2, Server: "css", Comment: "//"}
	HTML       = &Language{ID: "html", Name: "HTML", LSPID: "html", Lexer: "html", TabWidth: 2, Server: "html"}
	XML        = &Language{ID: "xml", Name: "XML", LSPID: "xml", Lexer: "xml", TabWidth: 2}
	Env        = &Language{ID: "dotenv", Name: "Env", LSPID: "dotenv", Lexer: "ini", TabWidth: 2, Comment: "#"}
	Makefile   = &Language{ID: "makefile", Name: "Makefile", LSPID: "makefile", Lexer: "makefile", TabWidth: 4, UseTabs: true, Comment: "#"}
	Text       = &Language{ID: "text", Name: "Text", LSPID: "plaintext", Lexer: "plaintext", TabWidth: 4}
)

// All lists every language, for config lookups.
var All = []*Language{JavaScript, JSX, TypeScript, TSX, JSON, JSONC, Python, YAML, Go, GoMod, GoSum, Bash, Markdown, CSS, SCSS, HTML, XML, Env, Makefile, Text}

var byExt = map[string]*Language{
	".js": JavaScript, ".mjs": JavaScript, ".cjs": JavaScript, ".jsx": JSX,
	".ts": TypeScript, ".mts": TypeScript, ".cts": TypeScript, ".tsx": TSX,
	".json": JSON, ".jsonc": JSONC,
	".py": Python, ".pyi": Python,
	".yml": YAML, ".yaml": YAML,
	".go": Go,
	".sh": Bash, ".bash": Bash,
	".md": Markdown, ".markdown": Markdown,
	".css": CSS, ".scss": SCSS, ".pcss": CSS,
	".html": HTML, ".htm": HTML,
	".xml": XML, ".xsd": XML, ".xsl": XML, ".xslt": XML, ".svg": XML,
	".env": Env,
	".mk":  Makefile,
}

var byName = map[string]*Language{
	"tsconfig.json": JSONC, "jsconfig.json": JSONC, ".eslintrc": JSON,
	"go.mod": GoMod, "go.sum": GoSum, "go.work": GoMod,
	".bashrc": Bash, ".profile": Bash, ".bash_profile": Bash, ".zshrc": Bash, ".envrc": Bash,
	"Makefile": Makefile, "makefile": Makefile, "GNUmakefile": Makefile,
}

// Detect picks a language from the file name, then its extension, then the
// shebang in firstLine.
func Detect(path, firstLine string) *Language {
	base := filepath.Base(path)
	if l, ok := byName[base]; ok {
		return l
	}
	if l, ok := byExt[strings.ToLower(filepath.Ext(base))]; ok {
		return l
	}
	if strings.HasPrefix(base, ".env.") { // .env.local, .env.example
		return Env
	}
	if strings.HasPrefix(firstLine, "#!") {
		sb := firstLine[2:]
		fields := strings.Fields(sb)
		if len(fields) > 0 {
			prog := filepath.Base(fields[0])
			if prog == "env" && len(fields) > 1 {
				prog = fields[1]
			}
			switch {
			case strings.HasPrefix(prog, "python"):
				return Python
			case prog == "bash" || prog == "sh" || prog == "zsh" || prog == "dash":
				return Bash
			case prog == "node":
				return JavaScript
			}
		}
	}
	return Text
}

// ByID finds a language by its ID.
func ByID(id string) *Language {
	for _, l := range All {
		if l.ID == id {
			return l
		}
	}
	return nil
}

// Indent is the effective indent style of one buffer.
type Indent struct {
	UseTabs  bool
	TabWidth int // display width of a tab, and spaces per level when !UseTabs
}

// Unit returns the text inserted for one indent level.
func (i Indent) Unit() string {
	if i.UseTabs {
		return "\t"
	}
	return strings.Repeat(" ", i.TabWidth)
}

// DetectIndent returns the language default, overridden by the style the
// file already uses. YAML never gets tabs.
func DetectIndent(l *Language, lines []string) Indent {
	ind := Indent{UseTabs: l.UseTabs, TabWidth: l.TabWidth}
	tabs, spaces := 0, 0
	widths := map[int]int{}
	prev := 0
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		switch line[0] {
		case '\t':
			tabs++
		case ' ':
			n := len(line) - len(strings.TrimLeft(line, " "))
			if n == len(line) {
				continue
			}
			spaces++
			if d := n - prev; d > 0 && d <= 8 {
				widths[d]++
			}
			prev = n
			continue
		}
		prev = 0
	}
	switch {
	case tabs > spaces && l != YAML:
		ind.UseTabs = true
	case spaces > tabs:
		ind.UseTabs = false
		best, bestN := 0, 0
		for w, n := range widths {
			if n > bestN || (n == bestN && w < best) {
				best, bestN = w, n
			}
		}
		if best >= 2 {
			ind.TabWidth = best
		}
	}
	if l == YAML {
		ind.UseTabs = false
	}
	return ind
}
