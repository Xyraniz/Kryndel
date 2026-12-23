package kry

import (
	"runtime"
	"testing"
)

func TestDirectELFRandomBytes(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("generated ELF execution requires Linux/amd64")
	}
	source := `println(unwrap_or(result_error(crypto_random_bytes(-1)), "unexpected success"))
println(unwrap_or(result_error(crypto_random_bytes(0)), "unexpected success"))
println(unwrap_or(result_error(crypto_random_bytes(1025)), "unexpected success"))
println(len(result_unwrap(crypto_random_bytes(1))))
println(len(result_unwrap(crypto_random_bytes(1024))))
let a = hex_encode(result_unwrap(crypto_random_bytes(32)))
let b = hex_encode(result_unwrap(crypto_random_bytes(32)))
println(a == b)
`
	assertDirectKIRMatchesInterpreter(t, source, "random-bytes")
}
