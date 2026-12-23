package kry

import "testing"

var byteCryptoPrograms = []struct{ name, source string }{
	{"equal", `println(crypto_constant_time_equal(bytes([0, 128, 255]), bytes([0, 128, 255])))
println(crypto_constant_time_equal(bytes([0, 128, 255]), bytes([0, 128, 254])))
println(crypto_constant_time_equal(string_to_bytes(""), string_to_bytes("")))`},
	{"different lengths", `println(crypto_constant_time_equal(string_to_bytes("a"), string_to_bytes("ab")))
println(crypto_constant_time_equal(string_to_bytes("ab"), string_to_bytes("a")))
println(crypto_constant_time_equal(string_to_bytes(""), string_to_bytes("a")))`},
	{"xor", `let a = bytes([0, 1, 128, 255])
let b = bytes([255, 3, 127, 255])
let result = crypto_xor(a, b)
println(is_ok(result))
println(hex_encode(result_unwrap(result)))
println(hex_encode(a))
println(hex_encode(b))`},
	{"empty xor", `println(hex_encode(result_unwrap(crypto_xor(string_to_bytes(""), string_to_bytes("")))))`},
	{"xor mismatch", `let result = crypto_xor(string_to_bytes("a"), string_to_bytes("ab"))
println(is_err(result))
println(unwrap_or(result_error(result), "missing"))`},
}

func TestDirectELFByteCryptoMatchesInterpreter(t *testing.T) {
	for _, test := range byteCryptoPrograms {
		t.Run(test.name, func(t *testing.T) {
			assertDirectKIRMatchesInterpreter(t, test.source, "byte-crypto")
		})
	}
}

func TestDirectPEByteCryptoMatchesInterpreter(t *testing.T) {
	for _, test := range byteCryptoPrograms {
		t.Run(test.name, func(t *testing.T) {
			out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, test.source, DefaultLimits())
			if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
				t.Fatalf("PE output/stderr/status = %q/%q/%d, want %q with no error (%v)", nativeOut, nativeErr, status, out, diagnostic)
			}
		})
	}
}
