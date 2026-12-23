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

func TestDirectELFFSCreateDir(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("generated ELF execution requires Linux/amd64")
	}
	root := t.TempDir()
	fresh := filepath.Join(root, "new-é")
	existing := filepath.Join(root, "existing")
	if err := os.Mkdir(existing, 0o755); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(root, "missing", "child")
	long := filepath.Join(root, strings.Repeat("x", 4100))
	paths := []string{fresh, existing, missing, "bad\x00path", long}
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	paths = append(paths, filepath.Join(file, "child"))
	if os.Geteuid() != 0 {
		locked := filepath.Join(root, "locked")
		if err := os.Mkdir(locked, 0o500); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(locked, 0o700)
		paths = append(paths, filepath.Join(locked, "child"))
	}
	want := []string{"ok"}
	for _, path := range paths[1:] {
		if strings.ContainsRune(path, 0) {
			want = append(want, "path contains NUL")
			continue
		}
		err := os.Mkdir(path, 0o755)
		if err == nil {
			t.Fatalf("expected mkdir %q to fail", path)
		}
		want = append(want, err.Error())
	}
	var source strings.Builder
	for _, path := range paths {
		fmt.Fprintf(&source, "match fs_create_dir(%s) { ok(_) => { println(\"ok\") } err(e) => { println(e) } }\n", strconv.Quote(path))
	}
	program, checker := testProgram(t, source.String())
	image, err := BuildDirectELF(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(root, "create-dir-test")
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
	if info, err := os.Stat(fresh); err != nil || !info.IsDir() {
		t.Fatalf("created directory: %v, %v", info, err)
	}
}

func TestDirectELFFSCreateDirRelative(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("generated ELF execution requires Linux/amd64")
	}
	root := t.TempDir()
	const source = `fn create(path: String) -> String {
    match fs_create_dir(path) {
        ok(_) => { return "ok" }
        err(message) => { return message }
    }
}
println(create("ignored/../made"))
println(create("made"))
`
	program, checker := testProgram(t, source)
	image, err := BuildDirectELF(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(root, "relative-test")
	if err := os.WriteFile(executable, image, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "made"), 0o755); err != nil {
		t.Fatal(err)
	}
	err = os.Mkdir(filepath.Join(root, "made"), 0o755)
	if err == nil {
		t.Fatal("expected existing directory")
	}
	wantError := err.Error()
	if err := os.Remove(filepath.Join(root, "made")); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "PWD="+root)
	out, err := cmd.CombinedOutput()
	if err != nil || string(out) != "ok\n"+wantError+"\n" {
		t.Fatalf("output %q error %v; want ok and %q", out, err, wantError)
	}
	if info, err := os.Stat(filepath.Join(root, "made")); err != nil || !info.IsDir() {
		t.Fatalf("created directory: %v, %v", info, err)
	}
}
