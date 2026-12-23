package kry

import (
	"bytes"
	"debug/pe"
	"strings"
	"testing"
)

func TestDirectPEOptionalBcryptImport(t *testing.T) {
	for _, test := range []struct {
		source string
		want   bool
	}{
		{"println(is_some(env_get(\"PATH\")))", false},
		{"println(is_ok(crypto_random_bytes(32)))", true},
	} {
		program, checker := testProgram(t, test.source)
		image, err := BuildDirectPE(program, checker, NativeTarget{OS: "windows", Arch: "amd64"})
		if err != nil {
			t.Fatal(err)
		}
		if got := bytes.Contains(image, []byte("bcrypt.dll\x00")); got != test.want {
			t.Fatalf("bcrypt import present=%v want=%v for %q", got, test.want, test.source)
		}
	}
}

func TestDirectPEBcryptImportDirectory(t *testing.T) {
	program, checker := testProgram(t, "println(is_ok(crypto_random_bytes(32)))")
	image, err := BuildDirectPE(program, checker, NativeTarget{OS: "windows", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := pe.NewFile(bytes.NewReader(image))
	if err != nil {
		t.Fatal(err)
	}
	header, ok := parsed.OptionalHeader.(*pe.OptionalHeader64)
	if !ok {
		t.Fatal("expected PE32+ header")
	}
	if got := header.DataDirectory[1].Size; got != 60 {
		t.Fatalf("import directory size=%d want=60", got)
	}
	symbols, err := parsed.ImportedSymbols()
	if err != nil {
		t.Fatal(err)
	}
	for _, symbol := range symbols {
		if strings.EqualFold(symbol, "BCryptGenRandom:bcrypt.dll") {
			return
		}
	}
	t.Fatalf("bcrypt symbol missing: %v", symbols)
}
