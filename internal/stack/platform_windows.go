package stack

import (
	"golang.org/x/sys/windows"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

func diskAvailable(dir string) (uint64, error) {
	path, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0, err
	}
	var free uint64
	err = windows.GetDiskFreeSpaceEx(path, &free, nil, nil)
	return free, err
}

func hide(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}
func hostsPath() string {
	dir, _ := windows.GetSystemWindowsDirectory()
	return filepath.Join(dir, "System32", "drivers", "etc", "hosts")
}
func Trust(home string, remove bool) error {
	dir, _ := windows.GetSystemDirectory()
	args := []string{"-user", "-addstore", "Root", filepath.Join(home, "data", "caddy", "pki", "authorities", "local", "root.crt")}
	if remove {
		fingerprint, err := certID(home)
		if err != nil {
			return err
		}
		args = []string{"-user", "-delstore", "Root", fingerprint}
	}
	cmd := exec.Command(filepath.Join(dir, "certutil.exe"), args...)
	hide(cmd)
	return cmd.Run()
}
func shellPath() string {
	dir, _ := windows.GetSystemDirectory()
	return filepath.Join(dir, "WindowsPowerShell", "v1.0", "powershell.exe")
}

// HeidiSQL 12 requires literal quotes around dotted addresses in GetCommandLineW.
func heidiCommand(c *exec.Cmd, args []string) {
	line := syscall.EscapeArg(c.Path) + " " + strings.Join(args, " ")
	c.SysProcAttr = &syscall.SysProcAttr{CmdLine: strings.Replace(line, "-h=127.0.0.1", `-h="127.0.0.1"`, 1)}
}
