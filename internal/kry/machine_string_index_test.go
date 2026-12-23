package kry

import "testing"

var stringIndexPrograms = []struct{ name, source string }{
	{"ascii", `println(unwrap_or(string_index_of("banana", "ana"), -1))
println(unwrap_or(string_index_of("banana", "banana"), -1))
println(unwrap_or(string_index_of("banana", "na"), -1))
println(unwrap_or(string_index_of("banana", "x"), -1))`},
	{"empty", `println(unwrap_or(string_index_of("", ""), -1))
println(unwrap_or(string_index_of("abc", ""), -1))
println(unwrap_or(string_index_of("", "a"), -1))`},
	{"unicode", `println(unwrap_or(string_index_of("é中👩zé", "👩"), -1))
println(unwrap_or(string_index_of("é中👩zé", "zé"), -1))
println(unwrap_or(string_index_of("é中👩zé", "é"), -1))
println(unwrap_or(string_index_of("é中👩zé", "中x"), -1))`},
	{"embedded zero", `println(unwrap_or(string_index_of("a\x00éz", "éz"), -1))
println(unwrap_or(string_index_of("a\x00éz", "\x00"), -1))`},
}

func TestDirectELFStringIndexMatchesInterpreter(t *testing.T) {
	for _, test := range stringIndexPrograms {
		t.Run(test.name, func(t *testing.T) {
			assertDirectKIRMatchesInterpreter(t, test.source, "string-index")
		})
	}
}

func TestDirectPEStringIndexMatchesInterpreter(t *testing.T) {
	for _, test := range stringIndexPrograms {
		t.Run(test.name, func(t *testing.T) {
			out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, test.source, DefaultLimits())
			if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
				t.Fatalf("PE output/stderr/status = %q/%q/%d, want %q with no error (%v)", nativeOut, nativeErr, status, out, diagnostic)
			}
		})
	}
}
