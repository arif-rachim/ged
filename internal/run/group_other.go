//go:build !unix

package run

import (
	"os/exec"
	"strconv"
)

func ownGroup(*exec.Cmd) {}

func endGroup(cmd *exec.Cmd, _ bool) {
	// npm starts node, which starts more: end the whole tree.
	if exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run() != nil {
		_ = cmd.Process.Kill()
	}
}
