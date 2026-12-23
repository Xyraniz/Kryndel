package kry

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDirectPEFSTempFile(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("requires Windows/amd64")
	}
	root := t.TempDir()
	t.Setenv("TMP", root)
	t.Setenv("TEMP", root)
	source := "println(is_err(fs_temp_file(\"bad/name\")))\n" +
		"println(is_err(fs_temp_file(\"bad\\\\name\")))\n" +
		"println(is_err(fs_temp_file(\"bad\\x00name\")))\n" +
		"let mut i: Int = 0\nwhile i < 24 { println(result_unwrap(fs_temp_file(\"\\u00e9\"))); i = i + 1 }\n"
	// Kryndel accepts UTF-8 literals directly.
	source = strings.ReplaceAll(source, "\\u00e9", "\u00e9")
	program, checker := testProgram(t, source)
	image, err := BuildDirectPE(program, checker, NativeTarget{OS: "windows", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(root, "temp.exe")
	if err := os.WriteFile(exe, image, 0755); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(exe).CombinedOutput()
	if err != nil {
		t.Fatalf("execution: %v %q", err, out)
	}
	lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(lines) != 27 || strings.Join(lines[:3], ",") != "true,true,true" {
		t.Fatalf("unexpected output: %q", out)
	}
	seen := map[string]bool{}
	for _, path := range lines[3:] {
		if filepath.Dir(path) != root || !strings.HasPrefix(filepath.Base(path), "\u00e9-") {
			t.Fatalf("unexpected temporary path %q", path)
		}
		if seen[path] {
			t.Fatalf("duplicate temporary path %q", path)
		}
		seen[path] = true
		info, err := os.Stat(path)
		if err != nil || info.Size() != 0 {
			t.Fatalf("temporary file %q: %v", path, err)
		}
	}
}
