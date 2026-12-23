package kry

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func TestDirectELFFSWriteMatchesInterpreter(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("generated ELF execution requires Linux/amd64")
	}
	root := t.TempDir()
	text := filepath.Join(root, "nested", "deeper", "é.txt")
	binary := filepath.Join(root, "nested", "raw.bin")
	empty := filepath.Join(root, "empty")
	target := filepath.Join(root, "target")
	link := filepath.Join(root, "link")
	normalized := filepath.Join(root, "normalized")
	unclean := root + "/never-created/.././normalized"
	longName := filepath.Join(root, strings.Repeat("x", 250))
	directory := filepath.Join(root, "directory")
	if err := os.Mkdir(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("untouched"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	source := "println(is_ok(fs_write_text(" + strconv.Quote(text) + ", \"first\")))\n" +
		"println(is_ok(fs_write_text(" + strconv.Quote(text) + ", \"é中🙂\\n\")))\n" +
		"println(is_ok(fs_write_bytes(" + strconv.Quote(binary) + ", string_to_bytes(\"raw\\x00bytes\"))))\n" +
		"println(is_ok(fs_write_text(" + strconv.Quote(empty) + ", \"\")))\n" +
		"println(is_ok(fs_write_text(" + strconv.Quote(unclean) + ", \"clean\")))\n" +
		"println(is_ok(fs_write_text(" + strconv.Quote(longName) + ", \"long name\")))\n" +
		"println(is_err(fs_write_text(" + strconv.Quote(link) + ", \"blocked\")))\n" +
		"println(is_err(fs_write_text(" + strconv.Quote(directory) + ", \"blocked\")))\n" +
		"println(unwrap_or(result_error(fs_write_text(\"bad\\x00path\", \"blocked\")), \"unexpected success\"))\n"
	assertDirectKIRMatchesInterpreter(t, source, "fs-write")
	for path, want := range map[string]string{text: "é中🙂\n", binary: "raw\x00bytes", empty: "", target: "untouched", normalized: "clean", longName: "long name"} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Errorf("file %q = %q, %v, want %q", path, got, err, want)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "never-created")); !os.IsNotExist(err) {
		t.Errorf("unclean path created an unnecessary directory: %v", err)
	}
	if err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			if matches, _ := filepath.Match("*.kryndel-write-*", entry.Name()); matches {
				t.Errorf("temporary file left behind: %s", path)
			}
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}
