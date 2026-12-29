//go:build !windows

package stack

import (
	"errors"
	"os/exec"
)

func diskAvailable(dir string) (uint64, error) { return 0, errors.New("Windows only") }
func hide(c *exec.Cmd)                         {}
func hostsPath() string                        { return "/etc/hosts" }
func Trust(home string, remove bool) error {
	return errors.New("Chỉ hỗ trợ cài chứng chỉ tự động trên Windows")
}
func shellPath() string                          { return "pwsh" }
func userPathStatus(home string) (string, error) { return "", errors.New("Chỉ hỗ trợ Windows") }
func integration(home, kind string, enable bool) (string, error) {
	return "", errors.New("Chỉ hỗ trợ Windows")
}

func heidiCommand(c *exec.Cmd, args []string) {}
