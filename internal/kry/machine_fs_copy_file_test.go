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
	"syscall"
	"testing"
	"time"
)

func TestDirectELFFSCopyFile(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("generated ELF execution requires Linux/amd64")
	}
	root := t.TempDir()
	src := filepath.Join(root, "source")
	dst := filepath.Join(root, "nested", "destination")
	link := filepath.Join(root, "source-link")
	badDst := filepath.Join(root, "destination-link")
	data := make([]byte, 2*1024*1024+137)
	for i := range data {
		data[i] = byte(i*37 + i/251)
	}
	if err := os.WriteFile(src, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(src, link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(src, badDst); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(root, "empty")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(root, "missing")
	nul := src + "\x00bad"
	cases := [][2]string{{src, dst}, {link, dst}, {src, src}, {empty, dst}, {missing, dst}, {root, dst}, {nul, dst}, {src, nul}, {src, badDst}}
	var source, expected strings.Builder
	for i, pair := range cases {
		fmt.Fprintf(&source, "match fs_copy_file(%s, %s) { ok(x) => { println(\"ok\") } err(e) => { println(e) } }\n", strconv.Quote(pair[0]), strconv.Quote(pair[1]))
		switch i {
		case 0, 1, 2, 3:
			expected.WriteString("ok\n")
		case 4:
			_, err := os.Open(missing)
			expected.WriteString(err.Error() + "\n")
		case 5:
			expected.WriteString((&os.PathError{Op: "read", Path: root, Err: syscall.EISDIR}).Error() + "\n")
		case 6, 7:
			expected.WriteString("path contains NUL\n")
		case 8:
			expected.WriteString("path denied by sandbox\n")
		}
	}
	program, checker := testProgram(t, source.String())
	image, err := BuildDirectELF(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(root, "copy-test")
	if err := os.WriteFile(executable, image, 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, executable).CombinedOutput()
	if err != nil || string(out) != expected.String() {
		t.Fatalf("copy output %q, want %q, err %v", out, expected.String(), err)
	}
	actual, err := os.ReadFile(src)
	if err != nil || string(actual) != string(data) {
		t.Fatalf("source changed: %v", err)
	}
	actual, err = os.ReadFile(dst)
	if err != nil || len(actual) != 0 {
		t.Fatalf("empty copy: %d, %v", len(actual), err)
	}
	if target, err := os.Readlink(badDst); err != nil || target != src {
		t.Fatalf("destination symlink: %q, %v", target, err)
	}
	// Repeat with the large source as the final operation to verify all bytes.
	program, checker = testProgram(t, fmt.Sprintf("match fs_copy_file(%s, %s) { ok(x) => { println(\"ok\") } err(e) => { println(e) } }\n", strconv.Quote(src), strconv.Quote(dst)))
	image, err = BuildDirectELF(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(executable, image, 0o700); err != nil {
		t.Fatal(err)
	}
	out, err = exec.CommandContext(ctx, executable).CombinedOutput()
	if err != nil || string(out) != "ok\n" {
		t.Fatalf("large copy: %q, %v", out, err)
	}
	actual, err = os.ReadFile(dst)
	if err != nil || string(actual) != string(data) {
		t.Fatalf("large copy differs: %v", err)
	}
	info, err := os.Stat(dst)
	if err != nil || info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("destination permissions: %v, %v", info, err)
	}
	entries, err := os.ReadDir(filepath.Dir(dst))
	if err != nil || len(entries) != 1 {
		t.Fatalf("temporary files leaked: %v, %v", entries, err)
	}
}

func TestDirectELFFSCopyFileConcurrent(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("generated ELF execution requires Linux/amd64")
	}
	root := t.TempDir()
	src, dst := filepath.Join(root, "source"), filepath.Join(root, "destination")
	data := strings.Repeat("0123456789abcdef", 1024*1024)
	if err := os.WriteFile(src, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	program, checker := testProgram(t, fmt.Sprintf("match fs_copy_file(%s, %s) { ok(x) => { println(\"ok\") } err(e) => { println(e) } }\n", strconv.Quote(src), strconv.Quote(dst)))
	image, err := BuildDirectELF(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(root, "copy-test")
	if err := os.WriteFile(executable, image, 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	start := make(chan struct{})
	results := make(chan string, 8)
	for i := 0; i < cap(results); i++ {
		go func() {
			<-start
			out, err := exec.CommandContext(ctx, executable).CombinedOutput()
			if err != nil || string(out) != "ok\n" {
				results <- fmt.Sprintf("%q, %v", out, err)
				return
			}
			results <- ""
		}()
	}
	close(start)
	for i := 0; i < cap(results); i++ {
		if result := <-results; result != "" {
			t.Errorf("concurrent copy: %s", result)
		}
	}
	actual, err := os.ReadFile(dst)
	if err != nil || string(actual) != data {
		t.Fatalf("concurrent destination differs: %v", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 3 {
		t.Fatalf("temporary files leaked: %v, %v", entries, err)
	}
}
