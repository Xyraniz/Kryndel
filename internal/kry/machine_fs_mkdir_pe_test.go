package kry

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func TestDirectPEFSMkdir(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("requires Windows/amd64")
	}
	root := t.TempDir()
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, []byte("blocker"), 0600); err != nil {
		t.Fatal(err)
	}
	quote := func(s string) string { return "\"" + strings.ReplaceAll(s, "\\", "\\\\") + "\"" }
	single := filepath.Join(root, "single")
	nested := filepath.Join(root, "\u00e9\u4e2d\U0001f642", "a", "b")
	cleaned := root + "\\missing\\..\\cleaned"
	long := root + strings.Repeat("\\longsegment", 30)
	source := "println(is_ok(fs_create_dir(" + quote(single) + ")))\n" +
		"println(is_ok(fs_create_dir(" + quote(single) + ")))\n" +
		"println(is_ok(fs_create_dir(" + quote(nested) + ")))\n" +
		"println(is_ok(fs_create_dir_all(" + quote(nested) + ")))\n" +
		"println(is_ok(fs_create_dir_all(" + quote(nested) + ")))\n" +
		"println(is_ok(fs_create_dir_all(" + quote(filepath.Join(file, "child")) + ")))\n" +
		"println(is_ok(fs_create_dir_all(" + quote(cleaned) + ")))\n" +
		"println(is_ok(fs_create_dir_all(" + quote(long) + ")))\n" +
		"println(is_ok(fs_create_dir_all(\"bad\\x00path\")))\n"
	program, checker := testProgram(t, source)
	image, err := BuildDirectPE(program, checker, NativeTarget{OS: "windows", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(root, "mkdir.exe")
	if err := os.WriteFile(exe, image, 0755); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(exe).CombinedOutput()
	if err != nil || string(out) != "true\nfalse\nfalse\ntrue\ntrue\nfalse\ntrue\ntrue\nfalse\n" {
		t.Fatalf("err=%v output=%q", err, out)
	}
	for _, path := range []string{single, nested, filepath.Join(root, "cleaned"), long} {
		info, err := os.Stat(path)
		if err != nil || !info.IsDir() {
			t.Fatalf("directory %q: %v", path, err)
		}
	}
}

func TestDirectPEFSMkdirAllConcurrent(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("requires Windows/amd64")
	}
	root := t.TempDir()
	dir := filepath.Join(root, "shared", "nested", "directory")
	quote := "\"" + strings.ReplaceAll(dir, "\\", "\\\\") + "\""
	program, checker := testProgram(t, "println(is_ok(fs_create_dir_all("+quote+")))")
	image, err := BuildDirectPE(program, checker, NativeTarget{OS: "windows", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(root, "mkdir.exe")
	if err := os.WriteFile(exe, image, 0755); err != nil {
		t.Fatal(err)
	}
	var group sync.WaitGroup
	errors := make(chan string, 16)
	for i := 0; i < cap(errors); i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			out, err := exec.Command(exe).CombinedOutput()
			if err != nil || string(out) != "true\n" {
				errors <- string(out)
			}
		}()
	}
	group.Wait()
	close(errors)
	for out := range errors {
		t.Errorf("concurrent mkdir: %q", out)
	}
}
