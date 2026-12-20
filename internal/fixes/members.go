package fixes

import (
	"regexp"
	"strings"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/lsp"
)

// ---- members that do not exist -------------------------------------------------

var (
	// TypeScript: Property 'y' does not exist on type 'A'.
	tsMemberRe = regexp.MustCompile(`^Property '([\w$]+)' does not exist on type '([\w$]+)'`)
	// Pyright: Cannot access attribute "y" for class "A*".
	pyMemberRe = regexp.MustCompile(`^Cannot access attribute "(\w+)" for class "(\w+)\*?"`)
	valueRe    = regexp.MustCompile(`^\s*=\s*(?:(true|false)|(-?[\d_.]+n?)|(["'` + "`" + `])|(\[)|(\{))`)
)

// addMember declares a property (TypeScript) or attribute (Python) that is
// used but missing from a class or interface of the same file, as WebStorm
// and PyCharm do.
func addMember(t text, p Problem) []Fix {
	if t.lang == "python" {
		if f := pyMemberRe.FindStringSubmatch(p.Message); f != nil {
			return t.addAttribute(p, f[1], f[2])
		}
		return nil
	}
	if !isTS(t.lang) {
		return nil
	}
	f := tsMemberRe.FindStringSubmatch(p.Message)
	if f == nil {
		return nil
	}
	return t.addProperty(p, f[1], f[2])
}

// usedAs looks behind the name at p: a call is not a property, and an
// assignment tells the type.
func (t text) usedAs(p Problem) (call bool, value string) {
	if p.Range.End.Line >= len(t.lines) {
		return false, ""
	}
	l := t.lines[p.Range.End.Line]
	rest := string(l[min(p.Range.End.Col, len(l)):])
	if strings.HasPrefix(strings.TrimLeft(rest, " \t"), "(") {
		return true, ""
	}
	if strings.HasPrefix(strings.TrimLeft(rest, " \t"), "==") {
		return false, ""
	}
	m := valueRe.FindStringSubmatch(rest)
	switch {
	case m == nil:
	case m[1] != "":
		return false, "boolean"
	case m[2] != "":
		return false, "number"
	case m[3] != "":
		return false, "string"
	case m[4] != "":
		return false, "array"
	case m[5] != "":
		return false, "object"
	}
	return false, ""
}

func (t text) declaration(kinds, name string) int {
	re := regexp.MustCompile(`^\s*(?:export\s+)?(?:default\s+)?(?:declare\s+)?(?:abstract\s+)?(?:` + kinds + `)\s+` + regexp.QuoteMeta(name) + `\b`)
	for i := range t.lines {
		if re.MatchString(t.line(i)) {
			return i
		}
	}
	return -1
}

func (t text) addProperty(p Problem, name, typ string) []Fix {
	if t.at(p.Range) != name {
		return nil
	}
	call, value := t.usedAs(p)
	if call {
		return nil
	}
	ln := t.declaration("class|interface", typ)
	if ln < 0 {
		return nil
	}
	isInterface := regexp.MustCompile(`\binterface\s`).MatchString(t.line(ln))
	// The line that opens the body.
	open := -1
	for i := ln; i < len(t.lines) && i < ln+5; i++ {
		if strings.Contains(t.line(i), "{") {
			open = i
			break
		}
	}
	if open < 0 {
		return nil
	}
	member := name
	if !isJS(t.lang) {
		ts := map[string]string{"boolean": "boolean", "number": "number", "string": "string", "array": "unknown[]", "object": "Record<string, unknown>", "": "any"}[value]
		member += ": " + ts
	}
	member += ";"
	kind := "property"
	if isInterface {
		kind = "member"
	}
	title := "Declare " + kind + " '" + name + "' in " + typ
	l := t.line(open)
	brace := strings.Index(l, "{")
	after := strings.TrimSpace(l[brace+1:])
	col := len([]rune(l[:brace+1]))
	if after != "" && after != "}" {
		// class A { x = 1 }
		return one(title, insert(buffer.Pos{Line: open, Col: col}, " "+member))
	}
	unit := "  "
	if open+1 < len(t.lines) {
		if in := indentOf(t.line(open + 1)); len(in) > len(indentOf(l)) && strings.TrimSpace(t.line(open+1)) != "}" {
			unit = in[len(indentOf(l)):]
		}
	}
	if after == "}" {
		// class A {}
		return one(title, replace(buffer.Range{Start: buffer.Pos{Line: open, Col: col}, End: buffer.Pos{Line: open, Col: len(t.lines[open])}},
			"\n"+indentOf(l)+unit+member+"\n"+indentOf(l)+"}"))
	}
	return one(title, insert(buffer.Pos{Line: open + 1}, indentOf(l)+unit+member+"\n"))
}

// addAttribute sets self.name in __init__, which it adds when the class has
// none.
func (t text) addAttribute(p Problem, name, class string) []Fix {
	if t.at(p.Range) != name {
		return nil
	}
	if call, _ := t.usedAs(p); call {
		return nil
	}
	ln := t.declaration("class", class)
	if ln < 0 {
		return nil
	}
	title := "Add attribute '" + name + "' to class " + class
	base := len(indentOf(t.line(ln)))
	unit := "    "
	end := ln // the last line of the class
	init, initIndent := -1, 0
	for i := ln + 1; i < len(t.lines); i++ {
		l := t.line(i)
		if strings.TrimSpace(l) == "" {
			continue
		}
		in := len(indentOf(l))
		if in <= base {
			break
		}
		if end == ln {
			unit = indentOf(l)[base:]
		}
		end = i
		if init < 0 && strings.HasPrefix(strings.TrimSpace(l), "def __init__(") {
			init, initIndent = i, in
		}
	}
	if init >= 0 {
		// The body of __init__: the lines after it indented more.
		last := init
		for i := init + 1; i < len(t.lines); i++ {
			l := t.line(i)
			if strings.TrimSpace(l) == "" {
				continue
			}
			if len(indentOf(l)) <= initIndent {
				break
			}
			last = i
		}
		in := strings.Repeat(" ", initIndent) + unit
		if last > init {
			in = indentOf(t.line(last))
			if len(in) <= initIndent {
				in = strings.Repeat(" ", initIndent) + unit
			}
		}
		e := insert(buffer.Pos{Line: last + 1}, in+"self."+name+" = None\n")
		if last+1 >= len(t.lines) {
			e = insert(buffer.Pos{Line: last, Col: len(t.lines[last])}, "\n"+in+"self."+name+" = None")
		}
		return []Fix{{Title: title, Edits: []lsp.RuneEdit{e}}}
	}
	ind := strings.Repeat(" ", base) + unit
	body := ind + "def __init__(self):\n" + ind + unit + "self." + name + " = None\n"
	if end > ln {
		body += "\n"
	}
	return one(title, insert(buffer.Pos{Line: ln + 1}, body))
}

// ---- Python packages -----------------------------------------------------------

// Pyright: Import "yaml" could not be resolved (from source).
var pyImportRe = regexp.MustCompile(`^Import "([\w.]+)" could not be resolved`)

// pipNames are the packages whose name differs from what is imported.
var pipNames = map[string]string{
	"yaml": "PyYAML", "cv2": "opencv-python", "PIL": "Pillow", "sklearn": "scikit-learn",
	"bs4": "beautifulsoup4", "dotenv": "python-dotenv", "jwt": "PyJWT", "dateutil": "python-dateutil",
	"attr": "attrs", "magic": "python-magic", "docx": "python-docx", "pptx": "python-pptx",
	"serial": "pyserial", "usb": "pyusb", "Crypto": "pycryptodome", "OpenSSL": "pyOpenSSL",
	"google.protobuf": "protobuf", "MySQLdb": "mysqlclient", "psycopg2": "psycopg2-binary",
	"telegram": "python-telegram-bot", "slugify": "python-slugify", "multipart": "python-multipart",
	"jose": "python-jose", "git": "GitPython", "fitz": "PyMuPDF", "skimage": "scikit-image",
}

// pipInstall offers to install the package of an import that is not found,
// as PyCharm does.
func pipInstall(t text, p Problem) []Fix {
	if t.lang != "python" {
		return nil
	}
	f := pyImportRe.FindStringSubmatch(p.Message)
	if f == nil {
		return nil
	}
	mod := f[1]
	if strings.HasPrefix(mod, ".") {
		return nil // a module of the project
	}
	name, ok := pipNames[mod]
	if !ok {
		top, _, _ := strings.Cut(mod, ".")
		if name, ok = pipNames[top]; !ok {
			name = top
		}
	}
	return []Fix{{Title: "Install package " + name, Install: name, Python: true}}
}
