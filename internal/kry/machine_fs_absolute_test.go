package kry

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestDirectELFFSAbsolutePathMatchesInterpreter(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("generated ELF execution requires Linux/amd64")
	}
	const source = `fn show(path: String) -> String {
    match fs_absolute_path(path) {
        ok(value) => { return value }
        err(message) => { return message }
    }
}
println(show(""))
println(show("."))
println(show("../a/./b"))
println(show("/tmp/../a"))
println(show("é/中"))
println(show("a\x00b"))
`
	assertDirectKIRMatchesInterpreter(t, source, "fs-absolute-path")
}

func TestDirectELFFSAbsolutePathPWD(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("generated ELF execution requires Linux/amd64")
	}
	root := t.TempDir()
	real := filepath.Join(root, "real")
	link := filepath.Join(root, "link")
	if err := os.Mkdir(real, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	program, checker := testProgram(t, "match fs_absolute_path(\"child\") { ok(value) => { println(value) } err(message) => { println(message) } }\n")
	image, err := BuildDirectELF(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(root, "absolute-test")
	if err := os.WriteFile(executable, image, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ pwd, want string }{
		{link, filepath.Join(link, "child")},
		{root, filepath.Join(real, "child")},
	} {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		cmd := exec.CommandContext(ctx, executable)
		cmd.Dir = real
		cmd.Env = append(os.Environ(), "PWD="+tc.pwd)
		out, err := cmd.CombinedOutput()
		cancel()
		if err != nil || strings.TrimSpace(string(out)) != tc.want {
			t.Fatalf("PWD %q: output %q error %v, want %q", tc.pwd, out, err, tc.want)
		}
	}
}
