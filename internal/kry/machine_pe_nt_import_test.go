package kry

import (
	"bytes"
	"debug/pe"
	"strings"
	"testing"
)

func TestDirectPENTImports(t *testing.T) {
	for _, test := range []struct {
		source     string
		nt, bcrypt bool
		size       uint32
	}{
		{"println(is_some(env_get(\"PATH\")))", false, false, 40},
		{"println(is_ok(fs_remove_dir_all(\"unused\")))", true, false, 60},
		{"println(is_ok(fs_remove_dir_all(\"unused\")))\nprintln(is_ok(crypto_random_bytes(32)))", true, true, 80},
	} {
		program, checker := testProgram(t, test.source)
		image, err := BuildDirectPE(program, checker, NativeTarget{OS: "windows", Arch: "amd64"})
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := pe.NewFile(bytes.NewReader(image))
		if err != nil {
			t.Fatal(err)
		}
		header := parsed.OptionalHeader.(*pe.OptionalHeader64)
		if got := header.DataDirectory[1].Size; got != test.size {
			t.Errorf("import directory size = %d, want %d", got, test.size)
		}
		symbols, err := parsed.ImportedSymbols()
		if err != nil {
			t.Fatal(err)
		}
		joined := strings.Join(symbols, "\n")
		if got := strings.Contains(joined, "NtCreateFile:ntdll.dll"); got != test.nt {
			t.Errorf("NT import = %v, want %v", got, test.nt)
		}
		if got := strings.Contains(joined, "BCryptGenRandom:bcrypt.dll"); got != test.bcrypt {
			t.Errorf("bcrypt import = %v, want %v", got, test.bcrypt)
		}
	}
}
