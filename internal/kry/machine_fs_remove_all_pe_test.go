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

func TestDirectPEFSRemoveAll(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("requires Windows/amd64")
	}
	root := t.TempDir()
	tree := filepath.Join(root, "tree")
	outside := filepath.Join(root, "outside")
	deep := tree + strings.Repeat("\\longsegment", 25)
	for _, path := range []string{deep, outside, filepath.Join(tree, "empty")} {
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{filepath.Join(deep, "雪"), filepath.Join(outside, "keep")} {
		if err := os.WriteFile(path, []byte("safe"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 350; i++ {
		if err := os.WriteFile(filepath.Join(tree, fmt.Sprintf("entry-%04d", i)), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	// Junctions normally need no elevated privileges. Keep the target outside
	// the tree being removed and verify it survives when creation succeeds.
	junction := filepath.Join(tree, "junction")
	makeJunction := func(path string) bool {
		cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
			"New-Item -ItemType Junction -Path $env:KRY_TEST_JUNCTION -Target $env:KRY_TEST_OUTSIDE -ErrorAction Stop | Out-Null")
		cmd.Env = append(os.Environ(), "KRY_TEST_JUNCTION="+path, "KRY_TEST_OUTSIDE="+outside)
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Logf("junction creation unavailable: %v %s", err, output)
		}
		return err == nil
	}
	junctionOK := makeJunction(junction)
	rootJunction := filepath.Join(root, "root-junction")
	rootJunctionOK := makeJunction(rootJunction)
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	q := strconv.Quote
	source := "println(is_ok(fs_remove_dir_all(" + q(tree) + ")))\n" +
		"println(is_ok(fs_remove_dir_all(" + q(tree) + ")))\n" +
		"println(is_ok(fs_remove_dir_all(" + q(file) + ")))\n" +
		"println(is_err(fs_remove_dir_all(\"bad\\x00path\")))\n"
	expected := strings.Repeat("true\n", 4)
	if rootJunctionOK {
		source += "println(is_ok(fs_remove_dir_all(" + q(rootJunction) + ")))\n"
		expected += "true\n"
	}
	program, checker := testProgram(t, source)
	image, err := BuildDirectPE(program, checker, NativeTarget{OS: "windows", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(root, "remove-tree.exe")
	if err := os.WriteFile(exe, image, 0755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, exe).CombinedOutput()
	if err != nil || string(out) != expected {
		t.Fatalf("native removal: output=%q err=%v junction=%v", out, err, junctionOK)
	}
	for _, path := range []string{tree, file} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("expected removed %q, got %v", path, err)
		}
	}
	if data, err := os.ReadFile(filepath.Join(outside, "keep")); err != nil || string(data) != "safe" {
		t.Errorf("outside target changed: %q %v", data, err)
	}
}
