package kry

import "testing"

var stringSlicePrograms = []struct{ name, source string }{
	{"ascii", `println(result_unwrap(string_slice("abcdef", 1, 4)))
println(result_unwrap(string_slice("abcdef", 0, 6)))
println(result_unwrap(string_slice("abcdef", 3, 3)))`},
	{"unicode", `println(result_unwrap(string_slice("aé中👩z", 1, 4)))
println(result_unwrap(string_slice("aé中👩z", -4, -1)))
println(result_unwrap(string_slice("aé中👩z", -1, 20)))`},
	{"clamping", `println("[" + result_unwrap(string_slice("abc", -100, 100)) + "]")
println("[" + result_unwrap(string_slice("abc", 3, 1)) + "]")
println("[" + result_unwrap(string_slice("abc", -1, -5)) + "]")
println("[" + result_unwrap(string_slice("", -1, 2)) + "]")`},
	{"embedded zero", `println(result_unwrap(string_slice("a\x00éz", 1, 3)))`},
}

func TestDirectELFStringSliceMatchesInterpreter(t *testing.T) {
	for _, test := range stringSlicePrograms {
		t.Run(test.name, func(t *testing.T) {
			assertDirectKIRMatchesInterpreter(t, test.source, "string-slice")
		})
	}
}

func TestDirectPEStringSliceMatchesInterpreter(t *testing.T) {
	for _, test := range stringSlicePrograms {
		t.Run(test.name, func(t *testing.T) {
			out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, test.source, DefaultLimits())
			if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
				t.Fatalf("PE output/stderr/status = %q/%q/%d, want %q with no error (%v)", nativeOut, nativeErr, status, out, diagnostic)
			}
		})
	}
}
