package kry

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDirectPEFSPathMatchesInterpreter(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("requires Windows/amd64")
	}
	root := t.TempDir()
	t.Setenv("TMP", root)
	t.Setenv("TEMP", root)
	quote := func(s string) string { return "\"" + strings.ReplaceAll(s, "\\", "\\\\") + "\"" }
	paths := []string{"", ".", "relative\\..\\file", root, root + "\\a\\..\\b\\", root + strings.Repeat("\\longsegment", 30), "\\\\?\\" + filepath.VolumeName(root) + "\\folder"}
	var source string
	for _, path := range paths {
		source += "println(result_unwrap(fs_absolute_path(" + quote(path) + ")))\n"
	}
	source += "println(is_err(fs_absolute_path(\"bad\\x00path\")))\n" +
		"println(fs_temp_dir())\nprintln(fs_temp_dir())\n"
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, source, DefaultLimits())
	if diagnostic != nil || status != 0 || nativeErr != "" || nativeOut != out {
		t.Fatalf("diagnostic=%v interpreter=%q native=%q stderr=%q status=%d", diagnostic, out, nativeOut, nativeErr, status)
	}
}
