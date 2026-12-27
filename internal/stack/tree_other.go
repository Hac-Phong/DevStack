//go:build !windows

package stack

import (
	"os/exec"
	"syscall"
)

func prepareTree(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }
func ownTree(c *exec.Cmd) (func(), error) {
	return func() { syscall.Kill(-c.Process.Pid, syscall.SIGKILL) }, nil
}
