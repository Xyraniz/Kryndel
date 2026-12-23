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

func TestDirectELFFSRemoveFile(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("generated ELF execution requires Linux/amd64")
	}
	root := t.TempDir()
	file := filepath.Join(root, "file")
	empty := filepath.Join(root, "empty")
	link := filepath.Join(root, "link")
	nonempty := filepath.Join(root, "nonempty")
	if err := os.WriteFile(file, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(empty, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing-target", link); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(nonempty, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nonempty, "child"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	paths := []string{file, empty, link, nonempty, filepath.Join(root, "missing"),
		filepath.Join(nonempty, "child", "nested"), "bad\x00path", filepath.Join(root, strings.Repeat("x", 4100))}
	if os.Geteuid() != 0 {
		locked := filepath.Join(root, "locked")
		if err := os.Mkdir(locked, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(locked, "child"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(locked, 0o500); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(locked, 0o700)
		paths = append(paths, filepath.Join(locked, "child"))
	}
	want := []string{"ok", "ok", "ok"}
	for _, path := range paths[3:] {
		if strings.ContainsRune(path, 0) {
			want = append(want, "path contains NUL")
			continue
		}
		err := os.Remove(path)
		if err == nil {
			t.Fatalf("expected remove %q to fail", path)
		}
		want = append(want, err.Error())
	}
	var source strings.Builder
	for _, path := range paths {
		fmt.Fprintf(&source, "match fs_remove_file(%s) { ok(_) => { println(\"ok\") } err(e) => { println(e) } }\n", strconv.Quote(path))
	}
	program, checker := testProgram(t, source.String())
	image, err := BuildDirectELF(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(root, "remove-test")
	if err := os.WriteFile(executable, image, 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, executable).CombinedOutput()
	if err != nil {
		t.Fatalf("native execution: %v: %s", err, out)
	}
	lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(lines) != len(want) {
		t.Fatalf("got %d lines, want %d", len(lines), len(want))
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Fatalf("case %d: got %q, want %q", i, lines[i], want[i])
		}
	}
	for _, path := range paths[:3] {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("%q still exists: %v", path, err)
		}
	}
	if _, err := os.Stat(filepath.Join(nonempty, "child")); err != nil {
		t.Fatalf("nonempty directory changed: %v", err)
	}
}

func TestDirectELFFSCreateAndRemove(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("generated ELF execution requires Linux/amd64")
	}
	root := t.TempDir()
	path := filepath.Join(root, "created")
	source := fmt.Sprintf("match fs_create_dir(%s) { ok(_) => { println(\"created\") } err(e) => { println(e) } }\n", strconv.Quote(path)) +
		fmt.Sprintf("match fs_remove_file(%s) { ok(_) => { println(\"removed\") } err(e) => { println(e) } }\n", strconv.Quote(path))
	program, checker := testProgram(t, source)
	image, err := BuildDirectELF(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(root, "combined-test")
	if err := os.WriteFile(executable, image, 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, executable).CombinedOutput()
	if err != nil || string(out) != "created\nremoved\n" {
		t.Fatalf("output %q error %v", out, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("directory still exists: %v", err)
	}
}
