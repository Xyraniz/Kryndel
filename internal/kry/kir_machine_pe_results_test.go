package kry

import "testing"

func TestDirectPEResultsMatchInterpreter(t *testing.T) {
	for _, test := range []struct{ name, source string }{
		{"inspection", `let good: Result[Int, String] = ok(42)
let bad: Result[Int, String] = err("café")
println(is_ok(good))
println(is_err(good))
println(is_ok(bad))
println(is_err(bad))
println(result_unwrap(good))
println(is_none(result_error(good)))
println(unwrap_or(result_error(bad), "missing"))`},
		{"returned values", `fn make(value: Int) -> Result[Int, Bool] { return ok(value) }
fn fail() -> Result[Int, Bool] { return err(false) }
println(result_unwrap(make(7)))
println(unwrap_or(result_error(fail()), true))`},
		{"string error", `let value: Result[Int, String] = err("café\x00中")
println(result_unwrap(value))`},
		{"integer error", `let value: Result[Int, Int] = err(-9223372036854775807 - 1)
println(min(10, result_unwrap(value)))`},
		{"unsigned error", `let high: UInt64 = u64(9223372036854775807) + u64(1)
let value: Result[Int, UInt64] = err(high)
println(result_unwrap(value))`},
		{"boolean errors", `let value: Result[Int, Bool] = err(false)
println(result_unwrap(value))`},
		{"true error", `let value: Result[Int, Bool] = err(true)
println(result_unwrap(value))`},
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
