package kry

import (
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func nativeSHA1Source() string {
	var source strings.Builder
	for _, size := range []int{0, 1, 55, 56, 63, 64, 65, 119, 120, 127, 128, 129, 1024, 4097} {
		fmt.Fprintf(&source, "println(hex_encode(crypto_sha1(string_to_bytes(%s))))\n", strconv.Quote(strings.Repeat("a", size)))
	}
	source.WriteString("fn digest(data: Bytes) -> Bytes { return crypto_sha1(data) }\n")
	source.WriteString("println(hex_encode(digest(bytes([0, 1, 127, 128, 255]))))\n")
	source.WriteString("println(hex_encode(digest(string_to_bytes(\"é中🙂\"))))\n")
	return source.String()
}

func TestDirectELFSHA1MatchesInterpreter(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("generated ELF execution requires Linux/amd64")
	}
	assertDirectKIRMatchesInterpreter(t, nativeSHA1Source(), "sha1")
}

func TestDirectPESHA1MatchesInterpreter(t *testing.T) {
	assertDirectPECryptoOutcome(t, nativeSHA1Source())
}
