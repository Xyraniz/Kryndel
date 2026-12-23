package kry

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDirectPEFSRemoveMove(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("requires Windows/amd64")
	}
	root := t.TempDir()
	src, dst := filepath.Join(root, "source"), filepath.Join(root, "destination")
	empty, nonempty := filepath.Join(root, "empty"), filepath.Join(root, "nonempty")
	for path, data := range map[string]string{src: "new", dst: "old", filepath.Join(root, "keep"): "safe"} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(empty, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(nonempty, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nonempty, "child"), []byte("safe"), 0600); err != nil {
		t.Fatal(err)
	}
	long := root + strings.Repeat("\\longsegment", 30)
	if err := os.MkdirAll(long, 0700); err != nil {
		t.Fatal(err)
	}
	longfile := filepath.Join(long, "file")
	if err := os.WriteFile(longfile, []byte("long"), 0600); err != nil {
		t.Fatal(err)
	}
	quote := func(s string) string { return "\"" + strings.ReplaceAll(s, "\\", "\\\\") + "\"" }
	source := "println(is_ok(fs_move_file(" + quote(src) + ", " + quote(dst) + ")))\n" +
		"println(is_ok(fs_move_file(" + quote(src) + ", " + quote(dst) + ")))\n" +
		"println(is_ok(fs_remove_file(" + quote(empty) + ")))\n" +
		"println(is_ok(fs_remove_file(" + quote(nonempty) + ")))\n" +
		"println(is_ok(fs_remove_file(" + quote(longfile) + ")))\n" +
		"println(is_ok(fs_remove_file(\"bad\\x00path\")))\n" +
		"println(is_ok(fs_move_file(" + quote(dst) + ", \"bad\\x00path\")))\n"
	program, checker := testProgram(t, source)
	image, err := BuildDirectPE(program, checker, NativeTarget{OS: "windows", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(root, "remove.exe")
	if err := os.WriteFile(exe, image, 0755); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(exe).CombinedOutput()
	if err != nil || string(out) != "true\nfalse\ntrue\nfalse\ntrue\nfalse\nfalse\n" {
		t.Fatalf("err=%v output=%q", err, out)
	}
	data, err := os.ReadFile(dst)
	if err != nil || string(data) != "new" {
		t.Fatalf("destination=%q err=%v", data, err)
	}
	for _, path := range []string{src, empty, longfile} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("expected removed %q: %v", path, err)
		}
	}
	if data, err := os.ReadFile(filepath.Join(nonempty, "child")); err != nil || string(data) != "safe" {
		t.Errorf("nonempty directory was modified: %q %v", data, err)
	}
}
