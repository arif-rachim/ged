package e2e

import (
	"os/exec"
	"testing"
)

func TestRunScript(t *testing.T) {
	if _, err := exec.LookPath("npm"); err != nil {
		t.Skip("no npm")
	}
	s := Start(t, Options{Files: map[string]string{
		"package.json": "{\n  \"scripts\": {\n    \"hello\": \"echo it-works && sleep 30\"\n  }\n}\n",
		"a.txt":        "text\n",
	}, Args: []string{"a.txt"}, LeavePATH: true})
	s.WaitFor("text")
	s.Press("alt+x")
	s.WaitFor("npm run hello")
	s.Press("enter")
	s.WaitFor("running…")
	s.WaitFor("│it-works")
	s.Press("ctrl+c")
	s.WaitFor("stopped after")
}
