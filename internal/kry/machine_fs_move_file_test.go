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

func TestDirectELFFSMoveFile(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("generated ELF execution requires Linux/amd64")
	}
	root := t.TempDir()
	path := func(name string) string { return filepath.Join(root, name) }
	for _, name := range []string{"source", "destination", "stable"} {
		if err := os.WriteFile(path(name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"dir", "other-dir", "source-dir"} {
		if err := os.Mkdir(path(name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(root, path("alias")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing-target", path("link")); err != nil {
		t.Fatal(err)
	}
	failures := [][2]string{
		{path("missing"), path("dir")},
		{path("dir"), path("dir")},
		{path("dir"), path("other-dir")},
		{path("stable"), path("dir")},
		{path("missing"), path("missing2")},
		{path("stable"), path("missing/child")},
		{path("stable/child"), path("destination")},
		{path("stable"), path(strings.Repeat("x", 4100))},
		{path(strings.Repeat("x", 4100)), path("dir")},
		{"bad\x00old", path("destination")},
		{path("stable"), "bad\x00new"},
	}
	if os.Geteuid() != 0 {
		if err := os.Mkdir(path("locked"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path("locked/child"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path("locked"), 0o500); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(path("locked"), 0o700)
		failures = append(failures, [2]string{path("locked/child"), path("moved-locked")})
	}
	want := []string{"ok", "ok", "ok", "ok"}
	for _, pair := range failures {
		if strings.ContainsRune(pair[0], 0) || strings.ContainsRune(pair[1], 0) {
			want = append(want, "path contains NUL")
			continue
		}
		err := os.Rename(pair[0], pair[1])
		if err == nil {
			t.Fatalf("expected rename %q to %q to fail", pair[0], pair[1])
		}
		want = append(want, err.Error())
	}
	var source strings.Builder
	pairs := append([][2]string{{path("source"), path("destination")}, {path("source-dir"), path("moved-dir")}, {path("link"), path("moved-link")}, {path("dir"), path("alias/dir")}}, failures...)
	for _, pair := range pairs {
		fmt.Fprintf(&source, "match fs_move_file(%s, %s) { ok(_) => { println(\"ok\") } err(e) => { println(e) } }\n", strconv.Quote(pair[0]), strconv.Quote(pair[1]))
	}
	program, checker := testProgram(t, source.String())
	image, err := BuildDirectELF(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	executable := path("move-test")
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
	if b, err := os.ReadFile(path("destination")); err != nil || string(b) != "source" {
		t.Fatalf("destination %q: %v", b, err)
	}
	if info, err := os.Stat(path("moved-dir")); err != nil || !info.IsDir() {
		t.Fatalf("moved directory: %v, %v", info, err)
	}
	if target, err := os.Readlink(path("moved-link")); err != nil || target != "missing-target" {
		t.Fatalf("moved link %q: %v", target, err)
	}
}
