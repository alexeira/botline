package setup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// target returns where a write to path must land. A symlink the user made
// (a dotfiles repo, say) is followed to its file, so the link survives the
// write; a dangling one is refused instead of creating a file at its far end.
func target(path string) (string, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return path, nil
	}
	if err != nil {
		return "", err
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return path, nil
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", fmt.Errorf("%s is a symlink that points nowhere", path)
	}
	return real, nil
}

// writeAtomic replaces path in one rename, so a crash never leaves a half
// written file. The temporary file is created in the same directory with
// mode 600 and only then widened to perm.
func writeAtomic(path string, data []byte, perm os.FileMode) error {
	path, err := target(path)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".botline-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Chmod(perm); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
