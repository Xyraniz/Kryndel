package kry

import "testing"

var arrayPopPrograms = []struct{ name, source string }{
	{"empty", `let values: Array[Int] = []
println(is_none(array_pop(values)))
println(unwrap_or(array_pop(values), -1))`},
	{"integers", `let values = [10, 20, 30]
println(is_some(array_pop(values)))
println(unwrap_or(array_pop(values), -1))
println(len(values))
println(values[0])`},
	{"unicode", `let values = ["a", "中👩"]
println(unwrap_or(array_pop(values), "missing"))
println(unwrap_or(array_pop(["single"]), "missing"))`},
	{"bool", `println(unwrap_or(array_pop([true, false]), true))`},
}

func TestDirectELFArrayPopMatchesInterpreter(t *testing.T) {
	for _, test := range arrayPopPrograms {
		t.Run(test.name, func(t *testing.T) {
			assertDirectKIRMatchesInterpreter(t, test.source, "array-pop")
		})
	}
}

func TestDirectPEArrayPopMatchesInterpreter(t *testing.T) {
	for _, test := range arrayPopPrograms {
		t.Run(test.name, func(t *testing.T) {
			out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, test.source, DefaultLimits())
			if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
				t.Fatalf("PE output/stderr/status = %q/%q/%d, want %q with no error (%v)", nativeOut, nativeErr, status, out, diagnostic)
			}
		})
	}
}
