package kry

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestDirectPEFSReadDir(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("requires Windows/amd64")
	}
	root := t.TempDir()
	dir := filepath.Join(root, "entries")
	empty := filepath.Join(root, "empty")
	for _, path := range []string{dir, empty} {
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{".hidden", "a", "Árbol", "雪", "..not-dot", "Z", "🙂"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 1200; i++ {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("entry-%04d-long-name", 1200-i)), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "subdir"), 0700); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var source, expected strings.Builder
	fmt.Fprintf(&source, "match fs_read_dir(%s) { ok(names) => { let mut i: Int = 0\n while i < len(names) { println(names[i])\n i = i + 1 }\n } err(e) => { println(e) } }\n", strconv.Quote(dir))
	for _, entry := range entries {
		expected.WriteString(entry.Name() + "\n")
	}
	fmt.Fprintf(&source, "println(len(result_unwrap(fs_read_dir(%s))))\n", strconv.Quote(empty))
	expected.WriteString("0\n")
	for _, path := range []string{filepath.Join(root, "missing"), filepath.Join(dir, "a"), dir + "\x00bad"} {
		fmt.Fprintf(&source, "println(is_err(fs_read_dir(%s)))\n", strconv.Quote(path))
		expected.WriteString("true\n")
	}
	program, checker := testProgram(t, source.String())
	image, err := BuildDirectPE(program, checker, NativeTarget{OS: "windows", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(root, "list.exe")
	if err := os.WriteFile(exe, image, 0755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, exe).CombinedOutput()
	if err != nil {
		t.Fatalf("native execution: %v, output %.300q", err, out)
	}
	if string(out) != expected.String() {
		got, want := strings.Split(string(out), "\n"), strings.Split(expected.String(), "\n")
		for i := 0; i < len(got) && i < len(want); i++ {
			if got[i] != want[i] {
				t.Fatalf("line %d: got %q, want %q", i, got[i], want[i])
			}
		}
		t.Fatalf("got %d lines, want %d", len(got), len(want))
	}
}
