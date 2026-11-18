package kry

import (
	"fmt"
	"os"
)

const projectLockName = ".kry-project.lock"

// The persistent lock file is never removed: unlinking a locked file would let
// another process lock a new inode while an earlier process still uses it.
func lockPackageProject(dir string) (func(), error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if info, err := root.Lstat(projectLockName); err == nil {
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("project lock must be a regular file")
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	file, err := root.OpenFile(projectLockName, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() {
		file.Close()
		return nil, fmt.Errorf("project lock must be a regular file")
	}
	unlock, err := lockPackageFile(file)
	if err != nil {
		file.Close()
		return nil, fmt.Errorf("cannot lock project; another package operation may be running: %w", err)
	}
	return func() {
		_ = unlock()
		_ = file.Close()
	}, nil
}
