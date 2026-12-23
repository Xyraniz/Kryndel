package kry

import "testing"

var stringRepeatPrograms = []struct{ name, source string }{
	{"values", `println(result_unwrap(string_repeat("ab", 3)))
println(result_unwrap(string_repeat("中", 2)))
println(result_unwrap(string_repeat("é", 1)))
println(result_unwrap(string_repeat("x", 0)))
println(result_unwrap(string_repeat("", 1000000)))`},
	{"invalid counts", `let negative = string_repeat("x", -1)
let large = string_repeat("x", 1000001)
println(is_err(negative))
println(unwrap_or(result_error(negative), "missing"))
println(unwrap_or(result_error(large), "missing"))`},
	{"byte limit", `let fits = string_repeat("é", 4)
let exceeds = string_repeat("é", 5)
let identity_exceeds = string_repeat("123456789", 1)
println(result_unwrap(fits))
println(is_err(exceeds))
println(is_err(identity_exceeds))
println(unwrap_or(result_error(exceeds), "missing"))`},
}

func TestDirectELFStringRepeatMatchesInterpreter(t *testing.T) {
	limits := DefaultLimits()
	limits.MaxStringBytes = 8
	for _, test := range stringRepeatPrograms {
		t.Run(test.name, func(t *testing.T) {
			assertDirectKIRMatchesInterpreter(t, test.source, "string-repeat", limits)
		})
	}
}

func TestDirectPEStringRepeatMatchesInterpreter(t *testing.T) {
	limits := DefaultLimits()
	limits.MaxStringBytes = 8
	for _, test := range stringRepeatPrograms {
		t.Run(test.name, func(t *testing.T) {
			out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, test.source, limits)
			if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
				t.Fatalf("PE output/stderr/status = %q/%q/%d, want %q with no error (%v)", nativeOut, nativeErr, status, out, diagnostic)
			}
		})
	}
}
