//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package kry

import (
	"os"

	"golang.org/x/sys/unix"
)

func lockPackageFile(file *os.File) (func() error, error) {
	fd := int(file.Fd())
	if err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		return nil, err
	}
	return func() error { return unix.Flock(fd, unix.LOCK_UN) }, nil
}
