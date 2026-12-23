package kry

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
)

func TestDirectELFFSReadBytesMatchesInterpreter(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("generated ELF execution requires Linux/amd64")
	}
	root := t.TempDir()
	binary := filepath.Join(root, "binary.bin")
	empty := filepath.Join(root, "empty.bin")
	text := filepath.Join(root, "text.txt")
	for path, content := range map[string][]byte{
		binary: {0, 0xff, 0x80, 0x41, 0x0a},
		empty:  {},
		text:   []byte("é中🙂"),
	} {
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	source := "println(hex_encode(result_unwrap(fs_read_bytes(" + strconv.Quote(binary) + "))))\n" +
		"println(len(result_unwrap(fs_read_bytes(" + strconv.Quote(empty) + "))))\n" +
		"println(hex_encode(result_unwrap(fs_read_bytes(" + strconv.Quote(text) + "))))\n" +
		"println(result_unwrap(fs_read_text(" + strconv.Quote(text) + ")))\n" +
		"println(unwrap_or(result_error(fs_read_text(" + strconv.Quote(binary) + ")), \"unexpected success\"))\n" +
		"println(is_err(fs_read_bytes(" + strconv.Quote(filepath.Join(root, "missing")) + ")))\n" +
		"println(is_err(fs_read_text(" + strconv.Quote(filepath.Join(root, "missing")) + ")))\n"
	assertDirectKIRMatchesInterpreter(t, source, "fs-read-bytes")
}

func TestDirectELFFSReadLimitsMatchInterpreter(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("generated ELF execution requires Linux/amd64")
	}
	root := t.TempDir()
	atLimit := filepath.Join(root, "at-limit")
	overLimit := filepath.Join(root, "over-limit")
	for path, size := range map[string]int{atLimit: 1024, overLimit: 1025} {
		if err := os.WriteFile(path, make([]byte, size), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	source := "println(len(result_unwrap(fs_read_bytes(" + strconv.Quote(atLimit) + "))))\n" +
		"println(unwrap_or(result_error(fs_read_bytes(" + strconv.Quote(overLimit) + ")), \"unexpected success\"))\n" +
		"println(unwrap_or(result_error(fs_read_text(" + strconv.Quote(overLimit) + ")), \"unexpected success\"))\n"
	limits := DefaultLimits()
	limits.MaxSourceBytes = 1024
	assertDirectKIRMatchesInterpreter(t, source, "fs-read-limits", limits)
}
