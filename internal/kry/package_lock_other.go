//go:build !windows && !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd

package kry

import (
	"errors"
	"os"
)

func lockPackageFile(_ *os.File) (func() error, error) {
	return nil, errors.New("project locking is unsupported on this operating system")
}
