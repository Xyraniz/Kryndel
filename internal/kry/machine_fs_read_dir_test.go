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

func TestDirectELFFSReadDir(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("generated ELF execution requires Linux/amd64")
	}
	root := t.TempDir()
	dir := filepath.Join(root, "entries")
	empty := filepath.Join(root, "empty")
	for _, path := range []string{dir, empty} {
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{".hidden", "a", "Árbol", "雪", "..not-dot", "Z"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 1200; i++ {
		name := fmt.Sprintf("entry-%04d-long-name", 1200-i)
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "subdir"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(empty, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	paths := []string{dir, empty, file, filepath.Join(root, "missing"), dir + "\x00bad", filepath.Join(root, strings.Repeat("x", 260)), "entries/../empty", "missing-relative", "entries/link"}
	if os.Geteuid() != 0 {
		locked := filepath.Join(root, "locked")
		if err := os.Mkdir(locked, 0); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(locked, 0o700)
		paths = append(paths, locked)
	}
	var source, expected strings.Builder
	for _, path := range paths {
		source.WriteString("println(\"BEGIN\")\n")
		fmt.Fprintf(&source, "match fs_read_dir(%s) { ok(names) => { let mut i: Int = 0\n while i < len(names) { println(names[i])\n i = i + 1 }\n } err(e) => { println(e) } }\n", strconv.Quote(path))
		expected.WriteString("BEGIN\n")
		if strings.ContainsRune(path, 0) {
			expected.WriteString("path contains NUL\n")
			continue
		}
		resolved := path
		if !filepath.IsAbs(path) {
			resolved = filepath.Join(root, path)
		}
		entries, err := os.ReadDir(resolved)
		if err != nil {
			expected.WriteString(err.Error() + "\n")
		} else {
			for _, entry := range entries {
				expected.WriteString(entry.Name() + "\n")
			}
		}
	}
	program, checker := testProgram(t, source.String())
	image, err := BuildDirectELF(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(root, "read-dir-test")
	if err := os.WriteFile(executable, image, 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("native execution: %v: %.500q", err, out)
	}
	if string(out) != expected.String() {
		got, want := strings.Split(string(out), "\n"), strings.Split(expected.String(), "\n")
		for i := 0; i < len(got) && i < len(want); i++ {
			if got[i] != want[i] {
				t.Fatalf("line %d: got %q, want %q", i, got[i], want[i])
			}
		}
		t.Fatalf("output length: got %d lines, want %d", len(got), len(want))
	}
}
