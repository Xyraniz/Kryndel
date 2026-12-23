package kry

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"
)

func TestDirectELFFSStatMatchesInterpreter(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("generated ELF execution requires Linux/amd64")
	}
	root := t.TempDir()
	file := filepath.Join(root, "é.txt")
	link := filepath.Join(root, "link")
	dangling := filepath.Join(root, "dangling")
	if err := os.WriteFile(file, []byte("hello 🙂"), 0o600); err != nil {
		t.Fatal(err)
	}
	stamp := time.Unix(1700000000, 0)
	if err := os.Chtimes(file, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	for target, name := range map[string]string{file: link, filepath.Join(root, "missing"): dangling} {
		if err := os.Symlink(target, name); err != nil {
			t.Fatal(err)
		}
	}
	var source string
	for _, path := range []string{file, root, link, dangling, filepath.Join(root, "missing"), "", "bad\x00path"} {
		quoted := strconv.Quote(path)
		source += "println(fs_is_file(" + quoted + "))\n"
		source += "println(fs_is_dir(" + quoted + "))\n"
		source += "println(is_err(fs_file_size(" + quoted + ")))\n"
		source += "println(is_err(fs_file_modified_time(" + quoted + ")))\n"
	}
	for _, path := range []string{file, root, link, dangling, filepath.Join(root, "missing"), ""} {
		source += "println(fs_exists(" + strconv.Quote(path) + "))\n"
	}
	source += "println(result_unwrap(fs_file_size(" + strconv.Quote(file) + ")))\n"
	source += "println(result_unwrap(fs_file_modified_time(" + strconv.Quote(link) + ")))\n"
	assertDirectKIRMatchesInterpreter(t, source, "fs-stat")
	assertDirectKIRMatchesInterpreter(t, "println(fs_exists(\"bad\\x00path\"))\n", "fs-exists-invalid")
}
