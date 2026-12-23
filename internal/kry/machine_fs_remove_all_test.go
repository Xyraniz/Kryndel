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

func TestDirectELFFSRemoveAll(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("generated ELF execution requires Linux/amd64")
	}
	root := t.TempDir()
	tree := filepath.Join(root, "tree")
	outside := filepath.Join(root, "outside")
	if err := os.MkdirAll(filepath.Join(tree, "nested", "deep"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(outside, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "keep"), []byte("safe"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, link := range []string{"outside-link", "dangling-link"} {
		target := outside
		if link == "dangling-link" {
			target = filepath.Join(root, "missing")
		}
		if err := os.Symlink(target, filepath.Join(tree, link)); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 1200; i++ {
		if err := os.WriteFile(filepath.Join(tree, "nested", fmt.Sprintf("file-%04d", i)), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(root, "root-link")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	paths := []string{tree, tree, link, filepath.Join(root, "missing"), root + "\x00bad"}
	var source strings.Builder
	for _, path := range paths {
		fmt.Fprintf(&source, "match fs_remove_dir_all(%s) { ok(x) => { println(\"ok\") } err(e) => { println(e) } }\n", strconv.Quote(path))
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
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, executable).CombinedOutput()
	if err != nil || string(out) != "ok\nok\nok\nok\npath contains NUL\n" {
		t.Fatalf("remove: %q, %v", out, err)
	}
	for _, path := range []string{tree, link} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Errorf("%s remains: %v", path, err)
		}
	}
	if data, err := os.ReadFile(filepath.Join(outside, "keep")); err != nil || string(data) != "safe" {
		t.Fatalf("symlink target changed: %q, %v", data, err)
	}
}

func TestDirectELFFSRemoveAllPermission(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" || os.Geteuid() == 0 {
		t.Skip("requires Linux/amd64 without root privileges")
	}
	root := t.TempDir()
	paths := []string{filepath.Join(root, "reference"), filepath.Join(root, "native")}
	for _, path := range paths {
		locked := filepath.Join(path, "locked")
		if err := os.MkdirAll(locked, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(locked, "keep"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(locked, 0); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(locked, 0o700)
	}
	// An unreadable empty directory can still be removed through its parent.
	empty := filepath.Join(root, "empty-locked")
	if err := os.Mkdir(empty, 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(empty, 0o700)
	// A path below an inaccessible parent reports the parent open error.
	blocked := filepath.Join(root, "blocked")
	if err := os.Mkdir(blocked, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(blocked, 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(blocked, 0o700)
	blockedChild := filepath.Join(blocked, "child")
	blockedReference := (Sandbox{}).RemoveAll(blockedChild)
	if blockedReference == nil {
		t.Fatal("expected inaccessible parent error")
	}
	reference := (Sandbox{}).RemoveAll(paths[0])
	if reference == nil {
		t.Fatal("expected permission error from reference")
	}
	program, checker := testProgram(t, fmt.Sprintf("match fs_remove_dir_all(%s) { ok(x) => { println(\"ok\") } err(e) => { println(e) } }\nmatch fs_remove_dir_all(%s) { ok(x) => { println(\"ok\") } err(e) => { println(e) } }\n", strconv.Quote(paths[1]), strconv.Quote(empty))+fmt.Sprintf("match fs_remove_dir_all(%s) { ok(x) => { println(\"ok\") } err(e) => { println(e) } }\n", strconv.Quote(blockedChild)))
	image, err := BuildDirectELF(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(root, "remove-test")
	if err := os.WriteFile(executable, image, 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, executable).CombinedOutput()
	want := strings.Replace(reference.Error(), paths[0], paths[1], 1) + "\nok\n" + blockedReference.Error() + "\n"
	if err != nil || string(out) != want {
		t.Fatalf("permission error: got %q, want %q, %v", out, want, err)
	}
}

func TestDirectELFFSRemoveAllRootGuard(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" || os.Geteuid() != 0 {
		t.Skip("requires Linux root and chroot")
	}
	chroot, err := exec.LookPath("chroot")
	if err != nil {
		t.Skip("chroot unavailable")
	}
	root := t.TempDir()
	sentinel := filepath.Join(root, "sentinel")
	if err := os.WriteFile(sentinel, []byte("safe"), 0o600); err != nil {
		t.Fatal(err)
	}
	program, checker := testProgram(t, "match fs_remove_dir_all(\"/\") { ok(x) => { println(\"unexpected\") } err(e) => { println(e) } }\n")
	image, err := BuildDirectELF(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "run"), image, 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, chroot, root, "/run").CombinedOutput()
	if err != nil && strings.Contains(string(out), "Operation not permitted") {
		t.Skip("chroot not permitted")
	}
	if err != nil || string(out) != "unlinkat /: device or resource busy\n" {
		t.Fatalf("root guard: %q, %v", out, err)
	}
	if data, err := os.ReadFile(sentinel); err != nil || string(data) != "safe" {
		t.Fatalf("sentinel changed: %q, %v", data, err)
	}
}
