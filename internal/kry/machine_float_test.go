package kry

import "testing"

const nativeFloatArithmeticProgram = `fn calculate(a: Float, b: Float) -> Float {
    return (a + b) * (a - b) / 2.0
}
let value = calculate(5.5, 1.5)
println(value == 14.0)
println(-value < -13.0)
println(-0.0 == 0.0)
println(0.25 < 0.5)
println(3.0 >= 3.0)
println(-2.0 != 2.0)
println(-2.0 <= -1.0)`

func TestDirectELFFloatArithmeticMatchesInterpreter(t *testing.T) {
	assertDirectKIRMatchesInterpreter(t, nativeFloatArithmeticProgram, "float-arithmetic")
}

func TestDirectPEFloatArithmeticMatchesInterpreter(t *testing.T) {
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, nativeFloatArithmeticProgram, DefaultLimits())
	if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
		t.Fatalf("PE float arithmetic = %q/%q/%d, want %q (%v)", nativeOut, nativeErr, status, out, diagnostic)
	}
}
