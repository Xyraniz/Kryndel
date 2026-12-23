package kry

import (
	"bytes"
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

func TestDirectPEFSWriteCopy(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("requires Windows/amd64")
	}
	root := t.TempDir()
	src := filepath.Join(root, "source")
	dst := filepath.Join(root, "nested", "copy")
	text := filepath.Join(root, "nested", "é.txt")
	raw := filepath.Join(root, "nested", "raw")
	empty := filepath.Join(root, "empty")
	missing := filepath.Join(root, "missing")
	data := make([]byte, 2*1024*1024+137)
	for i := range data {
		data[i] = byte(i*37 + i/251)
	}
	if err := os.WriteFile(src, data, 0600); err != nil {
		t.Fatal(err)
	}
	long := root + strings.Repeat("\\longsegment", 30)
	longFile := filepath.Join(long, "file")
	q := strconv.Quote
	source := "println(is_ok(fs_write_text(" + q(text) + ", \"first\")))\n" +
		"println(is_ok(fs_write_text(" + q(text) + ", \"é中🙂\\n\")))\n" +
		"println(is_ok(fs_write_bytes(" + q(raw) + ", string_to_bytes(\"raw\\x00bytes\"))))\n" +
		"println(is_ok(fs_write_text(" + q(empty) + ", \"\")))\n" +
		"println(is_ok(fs_write_text(" + q(longFile) + ", \"long\")))\n" +
		"println(is_ok(fs_copy_file(" + q(src) + ", " + q(dst) + ")))\n" +
		"println(is_err(fs_copy_file(" + q(missing) + ", " + q(dst) + ")))\n" +
		"println(is_err(fs_write_text(" + q(root) + ", \"blocked\")))\n" +
		"println(is_err(fs_write_text(\"bad\\x00path\", \"blocked\")))\n" +
		"println(is_err(fs_copy_file(" + q(src) + ", \"bad\\x00path\")))\n"
	program, checker := testProgram(t, source)
	image, err := BuildDirectPE(program, checker, NativeTarget{OS: "windows", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(root, "write.exe")
	if err := os.WriteFile(exe, image, 0755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, exe).CombinedOutput()
	if err != nil || string(out) != strings.Repeat("true\n", 10) {
		t.Fatalf("output=%q err=%v", out, err)
	}
	for path, want := range map[string][]byte{
		src: data, dst: data, text: []byte("é中🙂\n"), raw: []byte("raw\x00bytes"),
		empty: {}, longFile: []byte("long"),
	} {
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("%q: got %d bytes, want %d, err=%v", path, len(got), len(want), err)
		}
	}
	entries, err := os.ReadDir(filepath.Dir(dst))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".kryndel-write-") {
			t.Errorf("temporary file left behind: %s", entry.Name())
		}
	}
}
