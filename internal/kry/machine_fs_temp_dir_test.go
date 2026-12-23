package kry

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestDirectELFFSTempDir(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("generated ELF execution requires Linux/amd64")
	}
	program, checker := testProgram(t, "fn temp() -> String { return fs_temp_dir() }\nprintln(temp())\nlet xs: Array[Int] = [1, 2, 3]\nassert_eq(len(array_reverse(xs)), 3)\nprintln(temp())\n")
	image, err := BuildDirectELF(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(t.TempDir(), "temp-dir-test")
	if err := os.WriteFile(executable, image, 0o700); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		env  []string
		want string
	}{
		{[]string{}, "/tmp"},
		{[]string{"TMPDIR="}, "/tmp"},
		{[]string{"TMPDIR_EXTRA=wrong", "TMPDIR=/var/tmp"}, "/var/tmp"},
		{[]string{"TMPDIR=/tmp/é 中"}, "/tmp/é 中"},
		{[]string{"TMPDIR=" + string([]byte{0xff})}, string([]byte{0xff})},
		{[]string{"TMPDIR=first", "TMPDIR=last"}, "last"},
	}
	for _, tc := range cases {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		cmd := exec.CommandContext(ctx, executable)
		cmd.Env = tc.env
		out, err := cmd.CombinedOutput()
		cancel()
		if err != nil || string(out) != tc.want+"\n"+tc.want+"\n" {
			t.Fatalf("env %q: output %q error %v, want %q", tc.env, out, err, tc.want)
		}
	}
}
