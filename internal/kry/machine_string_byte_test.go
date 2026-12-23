package kry

import "testing"

var stringBytePrograms = []struct{ name, source string }{
	{"ascii", `println(result_unwrap(byte_at("abc", 0)))
println(result_unwrap(byte_at("abc", 2)))`},
	{"unicode bytes", `println(result_unwrap(byte_at("é中👩", 0)))
println(result_unwrap(byte_at("é中👩", 1)))
println(result_unwrap(byte_at("é中👩", 4)))
println(result_unwrap(byte_at("é中👩", 8)))`},
	{"out of range", `println(is_err(byte_at("abc", -1)))
println(unwrap_or(result_error(byte_at("abc", 3)), "missing"))
println(is_err(byte_at("", 0)))`},
	{"zero byte", `println(result_unwrap(byte_at("a\x00z", 1)))`},
}

func TestDirectELFStringByteAtMatchesInterpreter(t *testing.T) {
	for _, test := range stringBytePrograms {
		t.Run(test.name, func(t *testing.T) {
			assertDirectKIRMatchesInterpreter(t, test.source, "string-byte-at")
		})
	}
}

func TestDirectPEStringByteAtMatchesInterpreter(t *testing.T) {
	for _, test := range stringBytePrograms {
		t.Run(test.name, func(t *testing.T) {
			out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, test.source, DefaultLimits())
			if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
				t.Fatalf("PE output/stderr/status = %q/%q/%d, want %q with no error (%v)", nativeOut, nativeErr, status, out, diagnostic)
			}
		})
	}
}
