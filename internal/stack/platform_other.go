//go:build !windows

package stack

import (
	"errors"
	"os/exec"
)

func hide(c *exec.Cmd)  {}
func hostsPath() string { return "/etc/hosts" }
func Trust(home string, remove bool) error {
	return errors.New("Chỉ hỗ trợ cài chứng chỉ tự động trên Windows")
}
func shellPath() string { return "pwsh" }
func integration(home, kind string, enable bool) (string, error) {
	return "", errors.New("Chỉ hỗ trợ Windows")
}

func heidiCommand(c *exec.Cmd, args []string) {}
