package kry

import (
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func TestDirectELFSHA256MatchesInterpreter(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("generated ELF execution requires Linux/amd64")
	}
	var source strings.Builder
	for _, size := range []int{0, 1, 55, 56, 63, 64, 65, 119, 120, 127, 128, 129, 1024} {
		input := strings.Repeat("a", size)
		source.WriteString("println(hex_encode(crypto_sha256(string_to_bytes(" + strconv.Quote(input) + "))))\n")
	}
	source.WriteString("println(hex_encode(crypto_sha256(bytes([0, 1, 127, 128, 255]))))\n")
	source.WriteString("println(hex_encode(crypto_sha256(string_to_bytes(\"é中🙂\"))))\n")
	assertDirectKIRMatchesInterpreter(t, source.String(), "sha256")
}

func TestDirectELFHMACSHA256MatchesInterpreter(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("generated ELF execution requires Linux/amd64")
	}
	var source strings.Builder
	for _, keySize := range []int{0, 1, 32, 63, 64, 65, 131} {
		for _, messageSize := range []int{0, 55, 56, 64, 129} {
			key := strconv.Quote(strings.Repeat("k", keySize))
			message := strconv.Quote(strings.Repeat("m", messageSize))
			source.WriteString("println(hex_encode(crypto_hmac_sha256(string_to_bytes(" + key + "), string_to_bytes(" + message + "))))\n")
		}
	}
	source.WriteString("println(hex_encode(crypto_hmac_sha256(bytes([0, 255]), string_to_bytes(\"é中🙂\"))))\n")
	assertDirectKIRMatchesInterpreter(t, source.String(), "hmac-sha256")
}
