//go:build !windows

// Package proc has the few process helpers that differ between platforms.
package proc

import (
	"errors"
	"os/exec"
	"path/filepath"
)

// Hide does nothing outside Windows.
func Hide(*exec.Cmd) {}

// Reveal shows a file's folder, for development on other systems.
func Reveal(path string, isDir bool) error {
	if !isDir {
		path = filepath.Dir(path)
	}
	return exec.Command("open", path).Start()
}

// RunElevated is only available on Windows.
func RunElevated(string, string) error { return errors.New("only available on Windows") }
