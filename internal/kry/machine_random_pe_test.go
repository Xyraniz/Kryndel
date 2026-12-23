package kry

import (
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDirectPECryptoRandomBytes(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("requires Windows/amd64")
	}
	source := "println(is_err(crypto_random_bytes(0)))\n" +
		"println(is_err(crypto_random_bytes(-1)))\n" +
		"println(is_err(crypto_random_bytes(1025)))\n" +
		"println(hex_encode(result_unwrap(crypto_random_bytes(1))))\n" +
		"println(hex_encode(result_unwrap(crypto_random_bytes(1024))))\n" +
		"let mut i: Int = 0\nwhile i < 16 { println(hex_encode(result_unwrap(crypto_random_bytes(32)))); i = i + 1 }\n"
	program, checker := testProgram(t, source)
	image, err := BuildDirectPE(program, checker, NativeTarget{OS: "windows", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(t.TempDir(), "random.exe")
	if err := os.WriteFile(exe, image, 0755); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(exe).CombinedOutput()
	if err != nil {
		t.Fatalf("execution: %v %q", err, out)
	}
	lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(lines) != 21 || strings.Join(lines[:3], ",") != "true,true,true" {
		t.Fatalf("unexpected output: %q", out)
	}
	seen := map[string]bool{}
	for i, line := range lines[3:] {
		want := 32
		if i == 0 {
			want = 1
		}
		if i == 1 {
			want = 1024
		}
		data, err := hex.DecodeString(line)
		if err != nil || len(data) != want {
			t.Fatalf("sample %d: length=%d err=%v", i, len(data), err)
		}
		if i >= 2 {
			if seen[line] {
				t.Fatalf("duplicate 32-byte sample %d", i)
			}
			seen[line] = true
		}
	}
}
