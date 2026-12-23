package kry

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestDirectELFFSTempFile(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("generated ELF execution requires Linux/amd64")
	}
	root := t.TempDir()
	program, checker := testProgram(t, `
match fs_temp_file("sample") { ok(path) => { println(path) } err(e) => { println(e) } }
match fs_temp_file("bad/name") { ok(path) => { println(path) } err(e) => { println(e) } }
match fs_temp_file("bad\x00name") { ok(path) => { println(path) } err(e) => { println(e) } }
`)
	image, err := BuildDirectELF(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(root, "temp-file-test")
	if err := os.WriteFile(executable, image, 0o700); err != nil {
		t.Fatal(err)
	}
	run := func(dir string) []string {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, executable)
		cmd.Dir = root
		cmd.Env = []string{"TMPDIR=" + dir}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("native execution: %v: %q", err, out)
		}
		lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
		if len(lines) != 3 {
			t.Fatalf("unexpected output: %q", out)
		}
		if lines[1] != "createtemp bad/name-*: pattern contains path separator" {
			t.Fatalf("pattern error: %q", lines[1])
		}
		dirPrefix := dir
		if !strings.HasSuffix(dirPrefix, "/") {
			dirPrefix += "/"
		}
		if !strings.HasPrefix(lines[2], "open "+dirPrefix+"bad\x00name-") || !strings.HasSuffix(lines[2], ": invalid argument") {
			t.Fatalf("NUL error: %q", lines[2])
		}
		return lines
	}
	seen := make(map[string]bool)
	for i := 0; i < 20; i++ {
		name := run(root)[0]
		if filepath.Dir(name) != root || !strings.HasPrefix(filepath.Base(name), "sample-") || seen[name] {
			t.Fatalf("invalid or repeated path: %q", name)
		}
		seen[name] = true
		info, err := os.Stat(name)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 {
			t.Fatalf("file %q: %v %v", name, info, err)
		}
	}
	trailing := run(root + "/")[0]
	if filepath.Dir(trailing) != root {
		t.Fatalf("trailing separator: %q", trailing)
	}
	if os.Geteuid() != 0 {
		locked := filepath.Join(root, "locked")
		if err := os.Mkdir(locked, 0o500); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(locked, 0o700)
		line := run(locked)[0]
		if !strings.HasPrefix(line, "open "+locked+"/sample-") || !strings.HasSuffix(line, ": permission denied") {
			t.Fatalf("locked directory: %q", line)
		}
	}
	notDirectory := filepath.Join(root, "not-a-directory")
	if err := os.WriteFile(notDirectory, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	notDirError := run(notDirectory)[0]
	if !strings.HasPrefix(notDirError, "open "+notDirectory+"/sample-") || !strings.HasSuffix(notDirError, ": not a directory") {
		t.Fatalf("file as temporary directory: %q", notDirError)
	}
	missing := filepath.Join(root, "missing")
	line := run(missing)[0]
	if !strings.HasPrefix(line, "open "+missing+"/sample-") || !strings.HasSuffix(line, ": no such file or directory") {
		t.Fatalf("missing directory: %q", line)
	}
	if err := os.Mkdir(filepath.Join(root, "relative"), 0o700); err != nil {
		t.Fatal(err)
	}
	name := run("relative")[0]
	if filepath.Dir(name) != "relative" {
		t.Fatalf("relative TMPDIR: %q", name)
	}
	if _, err := os.Stat(filepath.Join(root, name)); err != nil {
		t.Fatal(err)
	}
}

func TestDirectELFFSTempFileLongName(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("generated ELF execution requires Linux/amd64")
	}
	root := t.TempDir()
	prefix := strings.Repeat("x", 260)
	source := "match fs_temp_file(" + strconv.Quote(prefix) + ") { ok(path) => { println(path) } err(e) => { println(e) } }\n"
	program, checker := testProgram(t, source)
	image, err := BuildDirectELF(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(root, "long-test")
	if err := os.WriteFile(executable, image, 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable)
	cmd.Env = []string{"TMPDIR=" + root}
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.HasPrefix(string(out), "open "+root+"/"+prefix+"-") || !strings.HasSuffix(string(out), ": file name too long\n") {
		t.Fatalf("long name: %q, %v", out, err)
	}
}
