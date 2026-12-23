package kry

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestDirectPEFSStatMatchesInterpreter(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("generated PE execution requires Windows/amd64")
	}
	root := t.TempDir()
	file := filepath.Join(root, "é中🙂.txt")
	if err := os.WriteFile(file, []byte("hello 🙂"), 0600); err != nil {
		t.Fatal(err)
	}
	stamp := time.Unix(1700000000, 123456700)
	if err := os.Chtimes(file, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	longdir := root + strings.Repeat("\\longsegment", 30)
	if err := os.MkdirAll(longdir, 0700); err != nil {
		t.Fatal(err)
	}
	longfile := filepath.Join(longdir, "file")
	if err := os.WriteFile(longfile, []byte("long"), 0600); err != nil {
		t.Fatal(err)
	}
	paths := []string{longfile, file, root, filepath.Join(root, "missing"), "", "bad\x00path", file + `\.`, file + `\`, root + `\missing\..\` + filepath.Base(file)}
	link := filepath.Join(root, "link")
	dangling := filepath.Join(root, "dangling")
	if os.Symlink(file, link) == nil {
		paths = append(paths, link)
	}
	if os.Symlink(filepath.Join(root, "missing"), dangling) == nil {
		paths = append(paths, dangling)
	}
	quote := func(value string) string {
		value = strings.ReplaceAll(value, "\\", "\\\\")
		value = strings.ReplaceAll(value, "\"", "\\\"")
		value = strings.ReplaceAll(value, string(rune(0)), "\\x00")
		return "\"" + value + "\""
	}
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			q := quote(path)
			source := "println(fs_is_file(" + q + "))\n" +
				"println(fs_is_dir(" + q + "))\n" +
				"println(is_err(fs_file_size(" + q + ")))\n" +
				"println(is_err(fs_file_modified_time(" + q + ")))\n"
			if path != "bad\x00path" {
				source += "println(fs_exists(" + q + "))\n"
			}
			out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, source, DefaultLimits())
			if diagnostic != nil || status != 0 || nativeErr != "" || nativeOut != out {
				t.Fatalf("path=%q diagnostic=%v interpreter=%q native=%q stderr=%q status=%d", path, diagnostic, out, nativeOut, nativeErr, status)
			}
		})
	}
	source := "println(result_unwrap(fs_file_size(" + quote(file) + ")))\n" +
		"println(result_unwrap(fs_file_modified_time(" + quote(file) + ")))\n"
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, source, DefaultLimits())
	if diagnostic != nil || status != 0 || nativeErr != "" || nativeOut != out {
		t.Fatalf("diagnostic=%v interpreter=%q native=%q stderr=%q status=%d", diagnostic, out, nativeOut, nativeErr, status)
	}
	out, diagnostic, nativeOut, nativeErr, status = runDirectPEBuiltinOutcome(t, `println(fs_exists("bad\x00path"))`, DefaultLimits())
	if diagnostic == nil || status != 1 || nativeOut != out || nativeErr != "kryndel: path contains NUL\n" {
		t.Fatalf("diagnostic=%v native=%q stderr=%q status=%d", diagnostic, nativeOut, nativeErr, status)
	}
}
