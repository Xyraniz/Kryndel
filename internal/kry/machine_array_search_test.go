package kry

import "testing"

func arraySearchPrograms() []struct{ name, source string } {
	return []struct{ name, source string }{
		{"integers", `let empty: Array[Int] = []
let values: Array[Int] = [5, -2, 5, 0]
println(array_contains(empty, 0))
println(is_none(array_index_of(empty, 0)))
println(array_contains(values, -2))
println(array_contains(values, 3))
println(unwrap_or(array_index_of(values, 5), -1))
println(unwrap_or(array_index_of(values, 0), -1))
println(unwrap_or(array_index_of(values, 9), -1))`},
		{"strings", `let values: Array[String] = ["a", "café\x00中", "a", ""]
println(array_contains(values, "café\x00中"))
println(array_contains(values, "café"))
println(unwrap_or(array_index_of(values, "a"), -1))
println(unwrap_or(array_index_of(values, ""), -1))
println(unwrap_or(array_index_of(values, "missing"), -1))`},
		{"bool and unsigned", `let flags: Array[Bool] = [false, true, false]
let numbers: Array[UInt64] = [u64(0), u64(9223372036854775807) + u64(1)]
println(array_contains(flags, true))
println(unwrap_or(array_index_of(flags, false), -1))
println(array_contains(numbers, u64(9223372036854775807) + u64(1)))
println(unwrap_or(array_index_of(numbers, u64(0)), -1))`},
		{"evaluation order", `fn values() -> Array[String] { println(1); return ["x", "y"] }
fn target() -> String { println(2); return "y" }
println(array_contains(values(), target()))
println(unwrap_or(array_index_of(values(), target()), -1))`},
	}
}

func TestDirectELFArraySearchMatchesInterpreter(t *testing.T) {
	for _, test := range arraySearchPrograms() {
		t.Run(test.name, func(t *testing.T) {
			assertDirectKIRMatchesInterpreter(t, test.source, "array-search")
		})
	}
}

func TestDirectPEArraySearchMatchesInterpreter(t *testing.T) {
	for _, test := range arraySearchPrograms() {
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
