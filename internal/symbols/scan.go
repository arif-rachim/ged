package symbols

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Kind is a symbol category.
type Kind uint8

const (
	KFunction Kind = iota + 1
	KMethod
	KClass
	KInterface
	KType
	KVariable
	KConstant
	KEnum
	KHeading
	KKey
	KFile
	KAction
)

// Badge is the one-character marker shown in lists.
func (k Kind) Badge() string {
	switch k {
	case KFunction:
		return "ƒ"
	case KMethod:
		return "m"
	case KClass:
		return "C"
	case KInterface:
		return "I"
	case KType:
		return "T"
	case KVariable:
		return "o"
	case KConstant:
		return "K"
	case KEnum:
		return "E"
	case KHeading:
		return "#"
	case KKey:
		return "k"
	case KFile:
		return "F"
	case KAction:
		return ">"
	}
	return "?"
}

// IsClassLike reports kinds shown by "Go to class".
func (k Kind) IsClassLike() bool {
	return k == KClass || k == KInterface || k == KType || k == KEnum
}

// FromLSP maps an LSP SymbolKind to a Kind.
func FromLSP(k int) Kind {
	switch k {
	case 12: // Function
		return KFunction
	case 6, 9: // Method, Constructor
		return KMethod
	case 5, 23: // Class, Struct
		return KClass
	case 11: // Interface
		return KInterface
	case 26: // TypeParameter
		return KType
	case 10: // Enum
		return KEnum
	case 14, 22: // Constant, EnumMember
		return KConstant
	case 20: // Key
		return KKey
	case 15: // String (marksman headings)
		return KHeading
	case 1: // File
		return KFile
	}
	return KVariable
}

// Symbol is one definition.
type Symbol struct {
	Name      string
	Kind      Kind
	Container string
	Path      string // absolute
	Line      int    // zero-based
	Col       int    // rune column
}

var (
	reJSFunc      = regexp.MustCompile(`^\s*(?:export\s+)?(?:default\s+)?(?:async\s+)?function\s*\*?\s*([A-Za-z_$][\w$]*)`)
	reJSClass     = regexp.MustCompile(`^\s*(?:export\s+)?(?:default\s+)?(?:abstract\s+)?class\s+([A-Za-z_$][\w$]*)`)
	reJSInterface = regexp.MustCompile(`^\s*(?:export\s+)?(?:declare\s+)?interface\s+([A-Za-z_$][\w$]*)`)
	reJSType      = regexp.MustCompile(`^\s*(?:export\s+)?(?:declare\s+)?type\s+([A-Za-z_$][\w$]*)\s*(?:<[^=]*>)?\s*=`)
	reJSEnum      = regexp.MustCompile(`^\s*(?:export\s+)?(?:declare\s+)?(?:const\s+)?enum\s+([A-Za-z_$][\w$]*)`)
	reJSVar       = regexp.MustCompile(`^\s*(?:export\s+)?(?:declare\s+)?(const|let|var)\s+([A-Za-z_$][\w$]*)\s*(?::[^=]+)?=\s*(.*)$`)
	reJSMethod    = regexp.MustCompile(`^\s*(?:(?:public|private|protected|static|async|readonly|override|abstract|get|set)\s+)*\*?\s*(#?[A-Za-z_$][\w$]*)\s*(?:<[^>]*>)?\s*\([^)]*\)?\s*(?::\s*[^{=;]+)?\s*(?:\{.*)?$`)
	reJSArrowProp = regexp.MustCompile(`^\s*(?:(?:public|private|protected|static|readonly)\s+)*([A-Za-z_$][\w$]*)\s*(?::[^=]+)?=\s*(?:async\s+)?(?:\([^)]*\)|[A-Za-z_$][\w$]*)\s*=>`)
	reArrow       = regexp.MustCompile(`^(?:async\s+)?(?:\([^)]*\)|[A-Za-z_$][\w$]*)\s*(?::[^=]+)?=>`)
	reJSDefault   = regexp.MustCompile(`^\s*export\s+default\s+([A-Za-z_$][\w$]*)\s*;?\s*$`)

	rePyDef   = regexp.MustCompile(`^(\s*)(?:async\s+)?def\s+([A-Za-z_]\w*)`)
	rePyClass = regexp.MustCompile(`^(\s*)class\s+([A-Za-z_]\w*)`)
	rePyVar   = regexp.MustCompile(`^([A-Za-z_]\w*)\s*(?::[^=]*)?=[^=]`)

	reGoFunc   = regexp.MustCompile(`^func\s+([A-Za-z_]\w*)`)
	reGoMethod = regexp.MustCompile(`^func\s*\(\s*(?:\w+\s+)?\*?\s*([A-Za-z_]\w*)(?:\[[^\]]*\])?\s*\)\s*([A-Za-z_]\w*)`)
	reGoType   = regexp.MustCompile(`^(?:type\s+|\t)([A-Za-z_]\w*)(?:\[[^\]]*\])?\s+(struct|interface|=?\s*\S+)`)
	reGoVar    = regexp.MustCompile(`^(const|var)\s+([A-Za-z_]\w*)`)
	reGoBlock  = regexp.MustCompile(`^(const|var|type)\s*\(\s*$`)
	reGoInner  = regexp.MustCompile(`^\t([A-Za-z_]\w*)\b`)

	reShFunc1 = regexp.MustCompile(`^\s*function\s+([A-Za-z_][\w:.-]*)`)
	reShFunc2 = regexp.MustCompile(`^\s*([A-Za-z_][\w:.-]*)\s*\(\s*\)\s*\{?`)

	reMdHead = regexp.MustCompile(`^(#{1,6})\s+(.+?)\s*#*\s*$`)

	reYAMLTop    = regexp.MustCompile(`^([A-Za-z_"'][^:#]*?)\s*:(?:\s|$)`)
	reYAMLSecond = regexp.MustCompile(`^(?:  |\t)([A-Za-z_"'][^:#]*?)\s*:(?:\s|$)`)
)

var jsKeywords = map[string]bool{"if": true, "for": true, "while": true, "switch": true, "catch": true, "return": true, "function": true, "else": true, "do": true, "try": true, "with": true, "new": true, "typeof": true, "await": true, "super": true, "import": true, "export": true}

// Scan extracts symbols from text. lang is the ged language ID.
func Scan(path, lang, text string) []Symbol {
	lines := strings.Split(text, "\n")
	var out []Symbol
	add := func(name string, k Kind, container string, line int, raw string, nameAt int) {
		col := 0
		if nameAt >= 0 {
			col = utf8.RuneCountInString(raw[:nameAt])
		}
		out = append(out, Symbol{Name: name, Kind: k, Container: container, Path: path, Line: line, Col: col})
	}
	switch lang {
	case "javascript", "javascriptreact", "typescript", "typescriptreact":
		scanJS(lines, add)
	case "python":
		scanPython(lines, add)
	case "go":
		scanGo(lines, add)
	case "bash":
		for i, l := range lines {
			if m := reShFunc1.FindStringSubmatchIndex(l); m != nil {
				add(l[m[2]:m[3]], KFunction, "", i, l, m[2])
			} else if m := reShFunc2.FindStringSubmatchIndex(l); m != nil {
				add(l[m[2]:m[3]], KFunction, "", i, l, m[2])
			}
		}
	case "markdown":
		fence := false
		for i, l := range lines {
			t := strings.TrimSpace(l)
			if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
				fence = !fence
				continue
			}
			if fence {
				continue
			}
			if m := reMdHead.FindStringSubmatchIndex(l); m != nil {
				add(l[m[4]:m[5]], KHeading, "", i, l, m[4])
			}
		}
	case "yaml":
		top := ""
		for i, l := range lines {
			if m := reYAMLTop.FindStringSubmatchIndex(l); m != nil {
				top = strings.Trim(l[m[2]:m[3]], `"'`)
				add(top, KKey, "", i, l, m[2])
			} else if m := reYAMLSecond.FindStringSubmatchIndex(l); m != nil && top != "" {
				add(strings.Trim(l[m[2]:m[3]], `"'`), KKey, top, i, l, m[2])
			}
		}
	}
	return out
}

type scope struct {
	name  string
	depth int
	class bool
}

func scanJS(lines []string, add func(string, Kind, string, int, string, int)) {
	var stack []scope
	depth := 0
	inComment := false
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if inComment {
			if strings.Contains(t, "*/") {
				inComment = false
			}
			continue
		}
		if strings.HasPrefix(t, "/*") && !strings.Contains(t, "*/") {
			inComment = true
			continue
		}
		if strings.HasPrefix(t, "//") || t == "" {
			continue
		}
		container := ""
		inClass := false
		if n := len(stack); n > 0 && stack[n-1].depth == depth {
			container = stack[n-1].name
			inClass = stack[n-1].class
		}
		opens := ""
		openClass := false
		switch {
		case reJSClass.MatchString(l):
			m := reJSClass.FindStringSubmatchIndex(l)
			name := l[m[2]:m[3]]
			add(name, KClass, "", i, l, m[2])
			opens, openClass = name, true
		case reJSInterface.MatchString(l):
			m := reJSInterface.FindStringSubmatchIndex(l)
			add(l[m[2]:m[3]], KInterface, "", i, l, m[2])
		case reJSEnum.MatchString(l):
			m := reJSEnum.FindStringSubmatchIndex(l)
			add(l[m[2]:m[3]], KEnum, "", i, l, m[2])
		case reJSType.MatchString(l) && depth == 0:
			m := reJSType.FindStringSubmatchIndex(l)
			add(l[m[2]:m[3]], KType, "", i, l, m[2])
		case reJSFunc.MatchString(l):
			m := reJSFunc.FindStringSubmatchIndex(l)
			add(l[m[2]:m[3]], KFunction, container, i, l, m[2])
		case reJSVar.MatchString(l) && (depth == 0 || container != ""):
			m := reJSVar.FindStringSubmatchIndex(l)
			kw, name, rest := l[m[2]:m[3]], l[m[4]:m[5]], strings.TrimSpace(l[m[6]:m[7]])
			k := KVariable
			switch {
			case strings.HasPrefix(rest, "function") || reArrow.MatchString(rest):
				k = KFunction
			case kw == "const" && isUpperIdent(name):
				k = KConstant
			case strings.HasPrefix(rest, "class"):
				k = KClass
			}
			add(name, k, container, i, l, m[4])
			if strings.HasSuffix(rest, "{") && k == KVariable {
				opens = name // object literal: its methods get this container
			}
		case reJSDefault.MatchString(l):
			// export default Foo; — a re-export of an existing name: skip.
		case container != "" && reJSArrowProp.MatchString(l):
			m := reJSArrowProp.FindStringSubmatchIndex(l)
			add(l[m[2]:m[3]], KMethod, container, i, l, m[2])
		case container != "" && reJSMethod.MatchString(l):
			m := reJSMethod.FindStringSubmatchIndex(l)
			name := l[m[2]:m[3]]
			if !jsKeywords[name] {
				k := KMethod
				if !inClass && name == "constructor" {
					k = KFunction
				}
				add(name, k, container, i, l, m[2])
			}
		}
		d0 := depth
		depth += braceDelta(l)
		if opens != "" && depth > d0 {
			stack = append(stack, scope{name: opens, depth: d0 + 1, class: openClass})
		}
		for len(stack) > 0 && depth < stack[len(stack)-1].depth {
			stack = stack[:len(stack)-1]
		}
	}
}

// braceDelta counts { minus } outside strings and line comments.
func braceDelta(l string) int {
	d := 0
	var quote rune
	prev := rune(0)
	for _, r := range l {
		if quote != 0 {
			if r == quote && prev != '\\' {
				quote = 0
			}
		} else {
			switch r {
			case '"', '\'', '`':
				quote = r
			case '{':
				d++
			case '}':
				d--
			case '/':
				if prev == '/' {
					return d
				}
			}
		}
		prev = r
	}
	return d
}

func isUpperIdent(s string) bool {
	has := false
	for _, r := range s {
		if unicode.IsLower(r) {
			return false
		}
		if unicode.IsUpper(r) {
			has = true
		}
	}
	return has
}

func scanPython(lines []string, add func(string, Kind, string, int, string, int)) {
	type cls struct {
		name   string
		indent int
	}
	var classes []cls
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		indent := len(l) - len(strings.TrimLeft(l, " \t"))
		for len(classes) > 0 && indent <= classes[len(classes)-1].indent {
			classes = classes[:len(classes)-1]
		}
		container := ""
		if len(classes) > 0 {
			container = classes[len(classes)-1].name
		}
		if m := rePyClass.FindStringSubmatchIndex(l); m != nil {
			name := l[m[4]:m[5]]
			add(name, KClass, container, i, l, m[4])
			classes = append(classes, cls{name, indent})
			continue
		}
		if m := rePyDef.FindStringSubmatchIndex(l); m != nil {
			k := KFunction
			if container != "" {
				k = KMethod
			}
			add(l[m[4]:m[5]], k, container, i, l, m[4])
			continue
		}
		if indent == 0 {
			if m := rePyVar.FindStringSubmatchIndex(l); m != nil {
				name := l[m[2]:m[3]]
				k := KVariable
				if isUpperIdent(name) {
					k = KConstant
				}
				add(name, k, "", i, l, m[2])
			}
		}
	}
}

func scanGo(lines []string, add func(string, Kind, string, int, string, int)) {
	block := ""
	for i, l := range lines {
		if block != "" {
			if strings.HasPrefix(l, ")") {
				block = ""
				continue
			}
			if block == "type" {
				if m := reGoType.FindStringSubmatchIndex(l); m != nil && strings.HasPrefix(l, "\t") && !strings.HasPrefix(l, "\t\t") {
					add(l[m[2]:m[3]], goTypeKind(l[m[4]:m[5]]), "", i, l, m[2])
				}
				continue
			}
			if m := reGoInner.FindStringSubmatchIndex(l); m != nil {
				k := KVariable
				if block == "const" {
					k = KConstant
				}
				add(l[m[2]:m[3]], k, "", i, l, m[2])
			}
			continue
		}
		if m := reGoBlock.FindStringSubmatch(l); m != nil {
			block = m[1]
			continue
		}
		switch {
		case reGoMethod.MatchString(l):
			m := reGoMethod.FindStringSubmatchIndex(l)
			add(l[m[4]:m[5]], KMethod, l[m[2]:m[3]], i, l, m[4])
		case reGoFunc.MatchString(l):
			m := reGoFunc.FindStringSubmatchIndex(l)
			add(l[m[2]:m[3]], KFunction, "", i, l, m[2])
		case strings.HasPrefix(l, "type "):
			if m := reGoType.FindStringSubmatchIndex(l); m != nil {
				add(l[m[2]:m[3]], goTypeKind(l[m[4]:m[5]]), "", i, l, m[2])
			}
		case reGoVar.MatchString(l):
			m := reGoVar.FindStringSubmatchIndex(l)
			k := KVariable
			if l[m[2]:m[3]] == "const" {
				k = KConstant
			}
			add(l[m[4]:m[5]], k, "", i, l, m[4])
		}
	}
}

func goTypeKind(s string) Kind {
	switch {
	case strings.HasPrefix(s, "struct"):
		return KClass
	case strings.HasPrefix(s, "interface"):
		return KInterface
	}
	return KType
}
