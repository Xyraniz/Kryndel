package kry

import "testing"

var hexEncodePrograms = []struct{ name, source string }{
	{"empty", `println(hex_encode(string_to_bytes("")))`},
	{"text", `println(hex_encode(string_to_bytes("café 中👩")))`},
	{"all digits", `println(hex_encode(bytes([0, 1, 9, 10, 15, 16, 127, 128, 160, 171, 205, 239, 255])))`},
	{"reuse", `let data = bytes([0, 16, 171, 255])
let encoded = hex_encode(data)
println(encoded)
println(hex_encode(data))
println(encoded)`},
}

func TestDirectELFHexEncodeMatchesInterpreter(t *testing.T) {
	for _, test := range hexEncodePrograms {
		t.Run(test.name, func(t *testing.T) {
			assertDirectKIRMatchesInterpreter(t, test.source, "hex-encode")
		})
	}
}

func TestDirectPEHexEncodeMatchesInterpreter(t *testing.T) {
	for _, test := range hexEncodePrograms {
		t.Run(test.name, func(t *testing.T) {
			out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, test.source, DefaultLimits())
			if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
				t.Fatalf("PE output/stderr/status = %q/%q/%d, want %q with no error (%v)", nativeOut, nativeErr, status, out, diagnostic)
			}
		})
	}
}

var hexDecodePrograms = []struct{ name, source string }{
	{"empty", `let value = hex_decode("")
println(is_ok(value))
println(hex_encode(result_unwrap(value)))`},
	{"mixed case", `let value = hex_decode("00019aBcDeFf80")
println(is_ok(value))
println(hex_encode(result_unwrap(value)))`},
	{"invalid", `let value = hex_decode("0g")
println(is_err(value))
println(unwrap_or(result_error(value), "missing"))`},
	{"odd", `let value = hex_decode("123")
println(is_err(value))
println(unwrap_or(result_error(value), "missing"))`},
	{"invalid positions", `println(is_err(hex_decode("/0")))
println(is_err(hex_decode("0:")))
println(is_err(hex_decode("@0")))
println(is_err(hex_decode("0G")))
println(is_err(hex_decode("` + "`" + `0")))
println(is_err(hex_decode("0é")))`},
}

func TestDirectELFHexDecodeMatchesInterpreter(t *testing.T) {
	for _, test := range hexDecodePrograms {
		t.Run(test.name, func(t *testing.T) {
			assertDirectKIRMatchesInterpreter(t, test.source, "hex-decode")
		})
	}
}

func TestDirectPEHexDecodeMatchesInterpreter(t *testing.T) {
	for _, test := range hexDecodePrograms {
		t.Run(test.name, func(t *testing.T) {
			out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, test.source, DefaultLimits())
			if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
				t.Fatalf("PE output/stderr/status = %q/%q/%d, want %q with no error (%v)", nativeOut, nativeErr, status, out, diagnostic)
			}
		})
	}
}
