package kry

import (
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func TestDirectELFHKDFSHA256MatchesInterpreter(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("generated ELF execution requires Linux/amd64")
	}
	var source strings.Builder
	for _, length := range []int{-1, 0, 1, 31, 32, 33, 64, 65, 255, 8160, 8161} {
		for _, salt := range []string{"", "salt", strings.Repeat("s", 80)} {
			call := fmt.Sprintf("crypto_hkdf_sha256(string_to_bytes(\"input é\"), string_to_bytes(%s), string_to_bytes(\"info 中\"), %d)", strconv.Quote(salt), length)
			if length < 1 || length > 8160 {
				fmt.Fprintf(&source, "println(unwrap_or(result_error(%s), \"unexpected success\"))\n", call)
			} else {
				fmt.Fprintf(&source, "println(hex_encode(crypto_sha256(result_unwrap(%s))))\n", call)
			}
		}
	}
	assertDirectKIRMatchesInterpreter(t, source.String(), "hkdf-sha256")
}
