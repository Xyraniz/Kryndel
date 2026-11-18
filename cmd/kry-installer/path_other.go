//go:build !windows

package main

import "errors"

func addToUserPath(string) error {
	return errors.New("updating PATH requires Windows")
}
