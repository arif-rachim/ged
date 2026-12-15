package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	c, err := Load(filepath.Join(dir, "missing.toml"))
	if err != nil || !c.Autosave.OnFocusLost {
		t.Fatalf("defaults: %v %+v", err, c.Autosave)
	}
	p := filepath.Join(dir, "config.toml")
	os.WriteFile(p, []byte(`
hot_exit = true
[autosave]
on_focus_lost = false
after_delay = true
delay_ms = 500
autosave_exclude = ["*.lock"]
[keys]
"ctrl+k" = "hover"
[servers.python]
commands = [["pyright-langserver", "--stdio"]]
`), 0o644)
	c, err = Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if !c.HotExit || c.Autosave.OnFocusLost || !c.Autosave.OnSwitch || c.Autosave.DelayMS != 500 || c.Autosave.Exclude[0] != "*.lock" {
		t.Fatalf("bad autosave %+v", c)
	}
	if c.Keys["ctrl+k"] != "hover" || c.Servers["python"].Commands[0][0] != "pyright-langserver" {
		t.Fatalf("bad keys/servers %+v", c)
	}
}
