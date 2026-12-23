package kry

import (
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func nativeSHA512Source() string {
	var source strings.Builder
	for _, hash := range []string{"crypto_sha384", "crypto_sha512"} {
		for _, size := range []int{0, 1, 111, 112, 127, 128, 129, 239, 240, 255, 256, 257, 4097} {
			fmt.Fprintf(&source, "println(hex_encode(%s(string_to_bytes(%s))))\n", hash, strconv.Quote(strings.Repeat("a", size)))
		}
		fmt.Fprintf(&source, "println(hex_encode(%s(bytes([0, 1, 127, 128, 255]))))\n", hash)
		fmt.Fprintf(&source, "println(hex_encode(%s(string_to_bytes(\"é中🙂\"))))\n", hash)
	}
	source.WriteString("fn digest(data: Bytes) -> Bytes { return crypto_sha512(crypto_sha384(data)) }\n")
	source.WriteString("println(hex_encode(digest(string_to_bytes(\"nested\"))))\n")
	return source.String()
}

func TestDirectELFSHA512FamilyMatchesInterpreter(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("generated ELF execution requires Linux/amd64")
	}
	assertDirectKIRMatchesInterpreter(t, nativeSHA512Source(), "sha512-family")
}

func TestDirectPESHA512FamilyMatchesInterpreter(t *testing.T) {
	assertDirectPECryptoOutcome(t, nativeSHA512Source())
}
