package kry

import "testing"

func TestDirectPEArraySetMatchesInterpreter(t *testing.T) {
	for _, test := range []struct{ name, source string }{
		{"immutable arrays", `let original: Array[Int] = [1, 2, 3]
let updated: Array[Int] = result_unwrap(array_set(original, 1, 9))
println(original[1])
println(updated[1])
println(updated[0])
println(updated[2])`},
		{"string values", `let original: Array[String] = ["a", "b"]
let updated: Array[String] = result_unwrap(array_set(original, 0, "café\x00中"))
println(original[0])
println(updated[0])
println(updated[1])`},
		{"invalid indices", `let empty: Array[Bool] = []
println(unwrap_or(result_error(array_set(empty, 0, true)), "unexpected"))
println(unwrap_or(result_error(array_set([true], -1, false)), "unexpected"))
println(unwrap_or(result_error(array_set([true], 1, false)), "unexpected"))`},
		{"evaluation order", `fn values() -> Array[Int] { println(1); return [3] }
fn mark(value: Int) -> Int { println(value); return value }
println(unwrap_or(result_error(array_set(values(), mark(-1), mark(7))), "unexpected"))`},
	} {
		t.Run(test.name, func(t *testing.T) {
			out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, test.source, DefaultLimits())
			wantStatus, wantErr := 0, ""
			if diagnostic != nil {
				wantStatus, wantErr = 1, "kryndel: "+diagnostic.Message+"\n"
			}
			if nativeOut != out || nativeErr != wantErr || status != wantStatus {
				t.Fatalf("PE output/stderr/status = %q/%q/%d, want %q/%q/%d", nativeOut, nativeErr, status, out, wantErr, wantStatus)
			}
		})
	}
}
