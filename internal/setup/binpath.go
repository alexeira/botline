package setup

import (
	"os"
	"os/exec"
	"path/filepath"
)

// BinaryPath is the path the Rex action and the resume rule should run. When
// the user's shell finds botline through a stable symlink (Homebrew's
// /opt/homebrew/bin/botline) and that is the running file, the symlink wins:
// os.Executable resolves to a versioned path that a brew upgrade deletes.
func BinaryPath() (string, error) {
	return binaryPath(exec.LookPath, os.Executable)
}

func binaryPath(lookPath func(string) (string, error), executable func() (string, error)) (string, error) {
	exe, err := executable()
	if err != nil {
		return "", err
	}
	if found, err := lookPath("botline"); err == nil {
		if abs, err := filepath.Abs(found); err == nil && sameFile(abs, exe) {
			return abs, nil
		}
	}
	return exe, nil
}

func sameFile(a, b string) bool {
	ia, err := os.Stat(a)
	if err != nil {
		return false
	}
	ib, err := os.Stat(b)
	return err == nil && os.SameFile(ia, ib)
}
