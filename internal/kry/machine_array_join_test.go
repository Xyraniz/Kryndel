package kry

import "testing"

var arrayJoinPrograms = []struct{ name, source string }{
	{"empty", `let values: Array[String] = []
println("[" + array_join(values, ",") + "]")`},
	{"single", `println("[" + array_join(["one"], ",") + "]")`},
	{"empty elements", `println("[" + array_join(["", "a", "", "b", ""], "|") + "]")`},
	{"unicode", `println(array_join(["café", "中", "👩"], " — "))`},
	{"empty separator", `println(array_join(["a", "b", "c"], ""))`},
	{"reuse", `let values = ["a", "b"]
let joined = array_join(values, "::")
println(joined)
println(array_join(values, "-"))
println(joined)`},
}

func TestDirectELFArrayJoinMatchesInterpreter(t *testing.T) {
	for _, test := range arrayJoinPrograms {
		t.Run(test.name, func(t *testing.T) {
			assertDirectKIRMatchesInterpreter(t, test.source, "array-join")
		})
	}
}

func TestDirectPEArrayJoinMatchesInterpreter(t *testing.T) {
	for _, test := range arrayJoinPrograms {
		t.Run(test.name, func(t *testing.T) {
			out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, test.source, DefaultLimits())
			if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
				t.Fatalf("PE output/stderr/status = %q/%q/%d, want %q with no error (%v)", nativeOut, nativeErr, status, out, diagnostic)
			}
		})
	}
}
