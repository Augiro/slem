// Package proc has the few process helpers that differ between platforms.
package proc

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// Hide stops a console program from flashing a window.
func Hide(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}

// Reveal shows a file or folder in Explorer.
func Reveal(path string, isDir bool) error {
	c := exec.Command("explorer.exe")
	arg := `/select,"` + path + `"`
	if isDir {
		arg = `"` + path + `"`
	}
	// Explorer parses its own command line, so build it verbatim.
	c.SysProcAttr = &syscall.SysProcAttr{CmdLine: "explorer.exe " + arg}
	return c.Start()
}

// RunElevated asks Windows to start a program as administrator.
func RunElevated(exe, dir string) error {
	verb, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	cwd, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, file, nil, cwd, windows.SW_SHOWNORMAL)
}
