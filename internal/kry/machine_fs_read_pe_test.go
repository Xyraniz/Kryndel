package kry

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDirectPEFSReadMatchesInterpreter(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("requires Windows/amd64")
	}
	root := t.TempDir()
	quote := func(path string) string {
		return "\"" + strings.ReplaceAll(path, "\\", "\\\\") + "\""
	}
	cases := []struct {
		name  string
		data  []byte
		valid bool
	}{
		{"empty", nil, true},
		{"unicode", []byte("\u00e9\u4e2d\U0001f642\n"), true},
		{"boundary", []byte(strings.Repeat("a", 4096)), true},
		{"grow", []byte(strings.Repeat("b", 120001)), true},
		{"binary", []byte{0, 0xff, 0xc0, 0x80, 0x7f}, false},
		{"truncated", []byte{0xe2, 0x82}, false},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(root, test.name)
			if err := os.WriteFile(path, test.data, 0600); err != nil {
				t.Fatal(err)
			}
			q := quote(path)
			source := "println(is_ok(fs_read_text(" + q + ")))\n" +
				"println(len(result_unwrap(fs_read_bytes(" + q + "))))\n" +
				"println(hex_encode(crypto_sha256(result_unwrap(fs_read_bytes(" + q + ")))))\n"
			if test.valid && len(test.data) < 100 {
				source += "println(result_unwrap(fs_read_text(" + q + ")))\n"
			}
			out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, source, DefaultLimits())
			if diagnostic != nil || status != 0 || nativeErr != "" || nativeOut != out {
				t.Fatalf("diagnostic=%v interpreter=%q native=%q stderr=%q status=%d", diagnostic, out, nativeOut, nativeErr, status)
			}
		})
	}
	longdir := root + strings.Repeat("\\longsegment", 30)
	if err := os.MkdirAll(longdir, 0700); err != nil {
		t.Fatal(err)
	}
	longfile := filepath.Join(longdir, "file")
	if err := os.WriteFile(longfile, []byte("long path"), 0600); err != nil {
		t.Fatal(err)
	}
	longSource := "println(result_unwrap(fs_read_text(" + quote(longfile) + ")))"
	longOut, longDiag, longNative, longErr, longStatus := runDirectPEBuiltinOutcome(t, longSource, DefaultLimits())
	if longDiag != nil || longStatus != 0 || longErr != "" || longNative != longOut {
		t.Fatalf("long path diagnostic=%v interpreter=%q native=%q stderr=%q status=%d", longDiag, longOut, longNative, longErr, longStatus)
	}
	missing := quote(filepath.Join(root, "missing"))
	source := "println(is_err(fs_read_text(" + missing + ")))\n" +
		"println(is_err(fs_read_bytes(\"bad\\x00path\")))\n"
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, source, DefaultLimits())
	if diagnostic != nil || status != 0 || nativeErr != "" || nativeOut != out {
		t.Fatalf("diagnostic=%v interpreter=%q native=%q stderr=%q status=%d", diagnostic, out, nativeOut, nativeErr, status)
	}
	for _, length := range []int{4499, 4500, 4501} {
		path := filepath.Join(root, "boundary")
		if err := os.WriteFile(path, []byte(strings.Repeat("x", length)), 0600); err != nil {
			t.Fatal(err)
		}
		limits := DefaultLimits()
		limits.MaxStringBytes = 4500
		source := "println(is_ok(fs_read_bytes(" + quote(path) + ")))"
		out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, source, limits)
		if diagnostic != nil || status != 0 || nativeErr != "" || nativeOut != out {
			t.Fatalf("length=%d diagnostic=%v interpreter=%q native=%q stderr=%q status=%d", length, diagnostic, out, nativeOut, nativeErr, status)
		}
	}
	path := filepath.Join(root, "limit")
	if err := os.WriteFile(path, []byte(strings.Repeat("x", 5000)), 0600); err != nil {
		t.Fatal(err)
	}
	limits := DefaultLimits()
	limits.MaxStringBytes = 4500
	source = "println(is_err(fs_read_text(" + quote(path) + ")))\n" +
		"println(is_err(fs_read_bytes(" + quote(path) + ")))\n"
	out, diagnostic, nativeOut, nativeErr, status = runDirectPEBuiltinOutcome(t, source, limits)
	if diagnostic != nil || status != 0 || nativeErr != "" || nativeOut != out {
		t.Fatalf("limit diagnostic=%v interpreter=%q native=%q stderr=%q status=%d", diagnostic, out, nativeOut, nativeErr, status)
	}
}
