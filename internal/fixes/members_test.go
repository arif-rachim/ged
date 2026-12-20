package fixes

import "testing"

func TestAddMember(t *testing.T) {
	const ts = "Property 'y' does not exist on type 'A'."
	const py = `Cannot access attribute "y" for class "A*"`
	for _, c := range []struct{ lang, src, msg, title, want string }{
		{"typescript", "class A {\n  x = 1\n}\na.«y»", ts, "Declare property 'y' in A", "class A {\n  y: any;\n  x = 1\n}\na.y"},
		{"typescript", "export class A { x = 1 }\na.«y» = 2", ts, "Declare property 'y' in A", "export class A { y: number; x = 1 }\na.y = 2"},
		{"typescript", "class A {}\nthis.«y» = 'a'", ts, "Declare property 'y' in A", "class A {\n  y: string;\n}\nthis.y = 'a'"},
		{"typescript", "interface A {\n    x: number\n}\na.«y» = true", ts, "Declare member 'y' in A", "interface A {\n    y: boolean;\n    x: number\n}\na.y = true"},
		{"javascript", "class A {\n  x = 1\n}\na.«y»", ts, "Declare property 'y' in A", "class A {\n  y;\n  x = 1\n}\na.y"},
		{"typescript", "class A {}\na.«y»()", ts, "", ""},            // a method, not a property
		{"typescript", "import { A } from './a'\na.«y»", ts, "", ""}, // not in this file
		{"python", "class A:\n    def __init__(self):\n        self.x = 1\n\n    def f(self):\n        return self.«y»", py, "Add attribute 'y' to class A",
			"class A:\n    def __init__(self):\n        self.x = 1\n        self.y = None\n\n    def f(self):\n        return self.y"},
		{"python", "class A:\n    def f(self):\n        return self.«y»", py, "Add attribute 'y' to class A",
			"class A:\n    def __init__(self):\n        self.y = None\n\n    def f(self):\n        return self.y"},
		{"python", "class A:\n  pass\n\na = A()\nprint(a.«y»)", py, "Add attribute 'y' to class A",
			"class A:\n  def __init__(self):\n    self.y = None\n\n  pass\n\na = A()\nprint(a.y)"},
		{"python", "class A:\n    pass\nA().«y»()", py, "", ""},
	} {
		lines, p := problem(t, c.src, c.msg)
		fs := For(lines, c.lang, p)
		if c.title == "" {
			for _, f := range fs {
				if !f.Last {
					t.Errorf("%s %q: unwanted %q", c.lang, c.src, f.Title)
				}
			}
			continue
		}
		if len(fs) == 0 || fs[0].Title != c.title {
			t.Errorf("%s %q: got %+v, want %q", c.lang, c.src, fs, c.title)
			continue
		}
		if got := apply(lines, fs[0]); got != c.want {
			t.Errorf("%s %s:\n got %q\nwant %q", c.lang, c.title, got, c.want)
		}
	}
}

func TestPipInstall(t *testing.T) {
	for msg, want := range map[string]string{
		`Import "requests" could not be resolved`:             "requests",
		`Import "yaml" could not be resolved from source`:     "PyYAML",
		`Import "google.protobuf" could not be resolved`:      "protobuf",
		`Import "flask_smorest.fields" could not be resolved`: "flask_smorest",
		`Import ".models" could not be resolved`:              "",
		`"x" is not defined`:                                  "",
	} {
		got := ""
		for _, f := range For([]string{"import x"}, "python", Problem{Message: msg}) {
			if f.Python {
				got += f.Install
			}
		}
		if got != want {
			t.Errorf("%s: %q, want %q", msg, got, want)
		}
	}
}
