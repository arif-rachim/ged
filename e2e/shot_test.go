//go:build !windows

package e2e

import (
	"fmt"
	"html"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
)

// cssColor turns a cell colour into CSS; def is used for the default.
func cssColor(c color.Color, def string) string {
	if c == nil {
		return def
	}
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
}

// HTML renders the screen with its colours, for looking at the layout.
func (s *Session) HTML() string {
	const fg, bg = "#d0d0d0", "#1c1c1c"
	w, h := s.emu.Width(), s.emu.Height()
	cx, cy := s.emu.CursorPosition().X, s.emu.CursorPosition().Y
	var b strings.Builder
	b.WriteString(`<html><body style="margin:0;background:` + bg + `"><pre style="margin:0;font:15px/18px 'JetBrains Mono','DejaVu Sans Mono',monospace;color:` + fg + `">`)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := s.emu.CellAt(x, y)
			if c == nil {
				b.WriteByte(' ')
				continue
			}
			if c.Width == 0 && c.Content == "" {
				continue
			}
			f, k := cssColor(c.Style.Fg, fg), cssColor(c.Style.Bg, bg)
			if c.Style.Attrs&uv.AttrReverse != 0 {
				f, k = k, f
			}
			st := "color:" + f + ";background:" + k
			if x == cx && y == cy && !s.emu.CursorHidden() {
				st += ";box-shadow:inset 2px 0 " + fg // ged's bar cursor
			}
			if c.Style.Attrs&uv.AttrBold != 0 {
				st += ";font-weight:bold"
			}
			if c.Style.Attrs&uv.AttrItalic != 0 {
				st += ";font-style:italic"
			}
			if c.Style.Attrs&uv.AttrFaint != 0 {
				st += ";opacity:.6"
			}
			if c.Style.Underline != 0 {
				st += ";text-decoration:underline " + map[bool]string{true: "wavy", false: "solid"}[c.Style.Underline == uv.UnderlineStyleCurly] + " " + cssColor(c.Style.UnderlineColor, f)
			}
			t := c.Content
			if t == "" {
				t = " "
			}
			b.WriteString(`<span style="` + st + `">` + html.EscapeString(t) + `</span>`)
		}
		b.WriteByte('\n')
	}
	b.WriteString("</pre></body></html>")
	return b.String()
}

// shot saves the screen as name.html in GED_SHOTS.
func (s *Session) shot(name string) {
	dir := os.Getenv("GED_SHOTS")
	if dir == "" {
		return
	}
	if err := os.WriteFile(filepath.Join(dir, name+".html"), []byte(s.HTML()), 0o644); err != nil {
		s.t.Fatal(err)
	}
}

// TestShots takes pictures of the main screens. It only runs with
// GED_SHOTS set to a folder; it checks nothing.
func TestShots(t *testing.T) {
	if os.Getenv("GED_SHOTS") == "" {
		t.Skip("GED_SHOTS not set")
	}
	src := `import { readFile } from "node:fs";

// A user of the shop.
export interface User {
  id: number;
  name: string;
}

export class Shop {
  private users: User[] = [];

  add(user: User): void {
    this.users.push(user);
  }

  find(id: number): User | undefined {
    return this.users.find((u) => u.id === id);
  }
}

const count = 42;
console.log("users", count);
`
	s := Start(t, Options{W: 120, H: 34, Files: map[string]string{
		"src/shop.ts":   src,
		"src/user.ts":   "export const x = 1;\n",
		"README.md":     "# Shop\n",
		"package.json":  "{}\n",
		"lib/util.ts":   "export {}\n",
		"lib/format.ts": "export {}\n",
	}, Args: []string{"src/shop.ts"}})
	s.WaitFor("class Shop")
	s.Press("down", "down", "down", "down", "down", "down", "down", "down", "down", "right", "right", "right", "right", "right", "right", "right")
	time.Sleep(700 * time.Millisecond)
	s.shot("1-editor")
	s.Press("f10")
	s.WaitFor("Save")
	s.shot("2-menu")
	s.Press("esc")
	s.RightClick("Shop {")
	time.Sleep(700 * time.Millisecond)
	s.shot("3-context")
	s.Press("esc")
	s.Press("ctrl+p")
	time.Sleep(700 * time.Millisecond)
	s.shot("4-picker")
	s.Press("esc")
	s.Press("alt+f")
	time.Sleep(300 * time.Millisecond)
	s.Type("users")
	time.Sleep(700 * time.Millisecond)
	s.shot("5-find")
	s.Press("alt+enter")
	time.Sleep(500 * time.Millisecond)
	s.Type("x")
	s.Press("alt+n")
	time.Sleep(300 * time.Millisecond)
	s.Type("user.ts")
	time.Sleep(500 * time.Millisecond)
	s.Press("enter")
	time.Sleep(500 * time.Millisecond)
	s.shot("6-panel")
}
