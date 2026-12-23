package kry

import "testing"

func TestDirectPEOptionsAndArrayLookupMatchInterpreter(t *testing.T) {
	for _, test := range []struct{ name, source string }{
		{"options", `let absent: Option[Int] = none()
let present: Option[Int] = some(41)
println(is_none(absent))
println(is_some(present))
println(is_none(present))
println(unwrap_or(absent, 7))
println(unwrap_or(present, 7))
let text: Option[String] = some("café\x00中")
println(unwrap_or(text, "missing"))
let flag: Option[Bool] = some(false)
println(unwrap_or(flag, true))`},
		{"array lookup", `let values: Array[String] = ["a", "b", "c"]
println(unwrap_or(array_get(values, 0), "missing"))
println(unwrap_or(array_get(values, 2), "missing"))
println(unwrap_or(array_get(values, 3), "missing"))
println(unwrap_or(array_get(values, -1), "missing"))
let flags: Array[Bool] = [false, true]
println(unwrap_or(array_get(flags, 0), true))
println(unwrap_or(array_get(flags, 1), false))`},
		{"extrema", `let empty: Array[Int] = []
let values: Array[Int] = [-9223372036854775807 - 1, 8, -4, 9223372036854775807]
println(is_none(array_min(empty)))
println(is_none(array_max(empty)))
println(unwrap_or(array_min(values), 0))
println(unwrap_or(array_max(values), 0))
println(unwrap_or(array_min([7]), 0))`},
		{"evaluation order and return", `fn mark(value: Int) -> Int { println(value); return value }
fn make(value: Int) -> Option[Int] { return some(value) }
println(unwrap_or(make(mark(1)), mark(2)))
println(unwrap_or(array_get([mark(3), mark(4)], mark(0)), mark(5)))`},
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
