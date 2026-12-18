//go:build !windows

package e2e

import (
	"os"
	"strings"
	"testing"
	"time"
)

const shopTS = `import { tax } from "./tax";

/**
 * Adds the **tax** to a price.
 *
 * - rounds down
 * @param price without tax
 */
export function total(price: number): number {
  return Math.floor(price * (1 + tax));
}

export class Cart {
  private prices: number[] = [];

  add(price: number): void {
    if (price > 0) {
      this.prices.push(total(price));
    }
  }
}

const cart = new Cart();
cart.add(total(10));
`

func TestUsageCountsAndDocsOnHover(t *testing.T) {
	old := waitTimeout
	waitTimeout = 60 * time.Second
	t.Cleanup(func() { waitTimeout = old })
	s := Start(t, Options{W: 120, Files: map[string]string{
		"go.mod":  "module example.com/demo\n\ngo 1.22\n",
		"main.go": "package main\n\nfunc main() {\n\tprintln(add(1, 2), add(3, 4))\n}\n\n// add sums two numbers.\nfunc add(first, second int) int {\n\treturn first + second\n}\n\nfunc unused() {}\n",
	}, Args: []string{"main.go"}, Env: goplsEnv(t)})
	s.WaitFor("int {   2 usages")
	s.WaitFor("func unused() {}   no usages")

	s.WaitFor("add(first: 3")
	x, y := s.Locate("add(first: 3")
	s.Move(x+1, y)
	s.WaitFor("add sums two numbers.")
	s.Move(x+1, y+12)
	s.WaitGone("   add sums two numbers.")

	x, y = s.Locate("2 usages")
	s.Click(x+2, y)
	s.WaitCursor(8, 6)
	s.WaitMatch(`(?i)usages of.*add`)
}

func TestBreadcrumbsAndSoftWrap(t *testing.T) {
	s := one(t, "a.js", "function run(a) {\n  if (a) {\n    call(\""+strings.Repeat("word ", 40)+"END\");\n  }\n}\n")
	s.GotoLine("3:5")
	s.WaitFor("run() › if")
	if contains(s.Screen(), "END") {
		t.Fatal("the line should run off the screen")
	}
	s.Press("alt+z")
	s.WaitFor("END\");")
	s.Press("end", "up", "up", "down")
	x, y := s.Locate("run() › if")
	s.Click(x+8, y)
	s.WaitCursor(2, 3)
	s.Run("Show or hide breadcrumbs")
	s.WaitGone("run() › if")
}

func TestColorSample(t *testing.T) {
	s := one(t, "a.css", ".a {\n  color: #ff8800;\n}\n")
	s.WaitFor("color: ■ #ff8800;")
	x, y := s.Locate("■ #ff")
	if got := cssColor(s.emu.CellAt(x, y).Style.Fg, ""); got != "#ff8800" {
		t.Fatalf("sample in %s", got)
	}
	s.GotoLine("2:10")
	s.Press("delete")
	s.Type("#")
	s.Save("a.css", ".a {\n  color: #ff8800;\n}\n")
}

// TestShotsEditor takes pictures like TestShots.
func TestShotsEditor(t *testing.T) {
	if os.Getenv("GED_SHOTS") == "" {
		t.Skip("GED_SHOTS not set")
	}
	old := waitTimeout
	waitTimeout = 60 * time.Second
	t.Cleanup(func() { waitTimeout = old })
	s := Start(t, Options{W: 130, H: 34, Files: map[string]string{
		"shop.ts": shopTS, "tax.ts": "export const tax = 0.11;\n", "tsconfig.json": "{\"compilerOptions\":{\"strict\":true}}\n",
		"a.css":     ":root {\n  --main: #3574f0;\n  --warn: rgb(242 197 92);\n}\n\n.card {\n  color: tomato;\n  background: hsl(210, 30%, 20%);\n}\n",
		"README.md": "# Shop\n\n" + strings.Repeat("A long paragraph that goes on in the next row of the editor. ", 8) + "\n\nThe end.\n",
	}, Args: []string{"shop.ts:17:24"}, Env: []string{"XDG_DATA_HOME=" + os.Getenv("XDG_DATA_HOME"), "PATH=" + os.Getenv("PATH")}})
	s.WaitFor("usages")
	s.shot("e1-editor")
	x, y := s.Locate("total(price)")
	s.Move(x+1, y)
	s.WaitMatch(`(?m)number\s*$|number  `)
	s.WaitFor("rounds down")
	s.shot("e2-docs")
	s.Move(x+1, y+12)
	for _, f := range [][2]string{{"a.css", "tomato"}, {"README.md", "The end"}} {
		s.Press("ctrl+p")
		s.Type(f[0])
		s.WaitFirstResult(f[0], f[0])
		s.Press("enter")
		s.WaitFor(f[1])
		if f[0] == "README.md" {
			s.Press("alt+z")
		}
		time.Sleep(700 * time.Millisecond)
		s.shot("e3-" + f[0])
	}
}
