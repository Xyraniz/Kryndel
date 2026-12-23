package kry

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

// The Go runtime supplies the reference parsing for raw Windows command lines.
func TestWindowsArgsReferenceHelper(t *testing.T) {
	if os.Getenv("KRY_TEST_ARGS_REFERENCE") != "1" {
		return
	}
	for i, arg := range os.Args {
		if arg == "--" {
			_ = json.NewEncoder(os.Stdout).Encode(os.Args[i+1:])
			os.Exit(0)
		}
	}
	os.Exit(2)
}

func TestDirectPEProcessArgsMatchesWindows(t *testing.T) {
	if runtime.GOARCH != "amd64" {
		t.Skip("requires amd64")
	}
	program, checker := testProgram(t, "let args = process_args()\nprintln(len(args))\nfor argument in args { println(argument) }\n")
	image, err := BuildDirectPE(program, checker, NativeTarget{OS: "windows", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "args.exe")
	if err := os.WriteFile(path, image, 0755); err != nil {
		t.Fatal(err)
	}
	reference, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ name, raw string }{
		{"empty", ""},
		{"unicode", "\"é中🙂\" \"\" plain"},
		{"slashes", "a\\b \"a b\\\\\" tail"},
		{"quotes", "\"a\"\"b\" c\\\"d \"unterminated"},
		{"whitespace", " \t a  b\t\"c d\"  "},
		{"long", "\"" + strings.Repeat("a b", 2000) + "\" end"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			ref := exec.Command(reference)
			ref.Env = append(os.Environ(), "KRY_TEST_ARGS_REFERENCE=1")
			ref.SysProcAttr = &syscall.SysProcAttr{CmdLine: syscall.EscapeArg(reference) + " -test.run=^TestWindowsArgsReferenceHelper$ -- " + test.raw}
			data, err := ref.Output()
			if err != nil {
				t.Fatal(err)
			}
			var args []string
			if err := json.Unmarshal(data, &args); err != nil {
				t.Fatalf("%v: %q", err, data)
			}
			cmd := exec.Command(path)
			cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: syscall.EscapeArg(path) + " " + test.raw}
			out, err := cmd.CombinedOutput()
			expected := fmt.Sprintf("%d\n", len(args))
			for _, arg := range args {
				expected += arg + "\n"
			}
			if err != nil || string(out) != expected {
				t.Fatalf("err=%v got=%q want=%q", err, out, expected)
			}
		})
	}
}
