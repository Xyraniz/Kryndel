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

func TestDirectELFFSCreateDirAll(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("generated ELF execution requires Linux/amd64")
	}
	root := t.TempDir()
	path := func(name string) string { return filepath.Join(root, name) }
	if err := os.Mkdir(path("existing"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path("file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path("existing"), path("link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing-target", path("dangling")); err != nil {
		t.Fatal(err)
	}
	success := []string{path("new/a/b"), path("existing"), path("link/child"), path("new/a/b")}
	failures := []string{path("file"), path("file/child"), path("dangling"), path("dangling/child"),
		path(strings.Repeat("x", 260)), path(strings.Repeat("x", 4100)), "bad\x00path"}
	if os.Geteuid() != 0 {
		if err := os.Mkdir(path("locked"), 0o500); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(path("locked"), 0o700)
		failures = append(failures, path("locked/child"))
	}
	want := make([]string, len(success))
	for i := range want {
		want[i] = "ok"
	}
	for _, name := range failures {
		if strings.ContainsRune(name, 0) {
			want = append(want, "path contains NUL")
			continue
		}
		err := os.MkdirAll(name, 0o755)
		if err == nil {
			t.Fatalf("expected mkdirall %q to fail", name)
		}
		want = append(want, err.Error())
	}
	var source strings.Builder
	for _, name := range append(success, failures...) {
		fmt.Fprintf(&source, "match fs_create_dir_all(%s) { ok(_) => { println(\"ok\") } err(e) => { println(e) } }\n", strconv.Quote(name))
	}
	program, checker := testProgram(t, source.String())
	image, err := BuildDirectELF(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	executable := path("mkdirall-test")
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
	for _, name := range []string{"new/a/b", "existing/child"} {
		if info, err := os.Stat(path(name)); err != nil || !info.IsDir() {
			t.Fatalf("directory %s: %v, %v", name, info, err)
		}
	}
}
