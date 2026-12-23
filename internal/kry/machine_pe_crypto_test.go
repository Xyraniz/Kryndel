package kry

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

func TestDirectPECryptoSHA256MatchesInterpreter(t *testing.T) {
	var source strings.Builder
	for _, size := range []int{0, 1, 55, 56, 63, 64, 65, 119, 120, 127, 128, 129, 1024} {
		fmt.Fprintf(&source, "println(hex_encode(crypto_sha256(string_to_bytes(%s))))\n", strconv.Quote(strings.Repeat("a", size)))
	}
	source.WriteString("println(hex_encode(crypto_sha256(bytes([0, 1, 127, 128, 255]))))\n")
	source.WriteString("println(hex_encode(crypto_sha256(string_to_bytes(\"é中🙂\"))))\n")
	assertDirectPECryptoOutcome(t, source.String())
}

func TestDirectPEHMACSHA256MatchesInterpreter(t *testing.T) {
	var source strings.Builder
	for _, keySize := range []int{0, 1, 32, 63, 64, 65, 131} {
		for _, messageSize := range []int{0, 55, 56, 64, 129} {
			fmt.Fprintf(&source, "println(hex_encode(crypto_hmac_sha256(string_to_bytes(%s), string_to_bytes(%s))))\n", strconv.Quote(strings.Repeat("k", keySize)), strconv.Quote(strings.Repeat("m", messageSize)))
		}
	}
	assertDirectPECryptoOutcome(t, source.String())
}

func TestDirectPEHKDFSHA256MatchesInterpreter(t *testing.T) {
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
	assertDirectPECryptoOutcome(t, source.String())
}

func assertDirectPECryptoOutcome(t *testing.T, source string) {
	t.Helper()
	limits := DefaultLimits()
	limits.MaxOutputBytes = 1 << 20
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, source, limits)
	if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
		t.Fatalf("PE output/stderr/status = %q/%q/%d, want %q with no error (%v)", nativeOut, nativeErr, status, out, diagnostic)
	}
}
