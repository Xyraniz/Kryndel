package kry

import (
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"testing"
)

func pbkdf2SHA256TestProgram(t *testing.T) (string, string) {
	t.Helper()
	var source, expected strings.Builder
	for _, password := range []string{"", "password", "input é", strings.Repeat("p", 64), strings.Repeat("p", 65), strings.Repeat("p", 129)} {
		for _, salt := range []string{"", "salt", strings.Repeat("s", 80)} {
			for _, tc := range []struct{ iterations, length int }{{1, 1}, {2, 31}, {17, 32}, {2, 33}, {3, 64}, {2, 65}} {
				call := fmt.Sprintf("crypto_pbkdf2_sha256(string_to_bytes(%s), string_to_bytes(%s), %d, %d)", strconv.Quote(password), strconv.Quote(salt), tc.iterations, tc.length)
				fmt.Fprintf(&source, "println(hex_encode(result_unwrap(%s)))\n", call)
				derived, err := cryptoPBKDF2SHA256([]byte(password), []byte(salt), tc.iterations, tc.length)
				if err != nil {
					t.Fatal(err)
				}
				fmt.Fprintln(&expected, hex.EncodeToString(derived))
			}
		}
	}
	fmt.Fprintln(&source, `println(hex_encode(result_unwrap(crypto_pbkdf2_sha256(string_to_bytes("password"), string_to_bytes("salt"), 4096, 32))))`)
	derived, err := cryptoPBKDF2SHA256([]byte("password"), []byte("salt"), 4096, 32)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintln(&expected, hex.EncodeToString(derived))
	for _, tc := range []struct{ iterations, length int }{{0, 32}, {-1, 32}, {1, 0}, {1, -1}, {1, 1048577}} {
		fmt.Fprintf(&source, "println(unwrap_or(result_error(crypto_pbkdf2_sha256(string_to_bytes(\"p\"), string_to_bytes(\"s\"), %d, %d)), \"unexpected success\"))\n", tc.iterations, tc.length)
		_, err := cryptoPBKDF2SHA256([]byte("p"), []byte("s"), tc.iterations, tc.length)
		if err == nil {
			t.Fatal("expected invalid parameters")
		}
		fmt.Fprintln(&expected, err)
	}
	return source.String(), expected.String()
}

func TestDirectPBKDF2SHA256(t *testing.T) {
	source, expected := pbkdf2SHA256TestProgram(t)
	out, err := runDirectFloatProgram(t, source)
	if err != nil || string(out) != expected {
		t.Fatalf("native PBKDF2 differs from reference: %v\ngot %s\nwant %s", err, out, expected)
	}
}

func TestDirectELFPBKDF2SHA256MatchesInterpreter(t *testing.T) {
	source, _ := pbkdf2SHA256TestProgram(t)
	assertDirectKIRMatchesInterpreter(t, source, "pbkdf2-sha256")
}
