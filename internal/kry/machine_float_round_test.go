package kry

import "testing"

const nativeFloatRoundProgram = `fn check(x: Float) -> Nil {
    println(floor(x))
    println(ceil(x))
    println(round(x))
    println(trunc(x))
    println(sign(x))
    println(is_finite(x))
    println(is_nan(x))
}
check(0.0)
check(-0.0)
check(0.25)
check(-0.25)
check(0.5)
check(-0.5)
check(1.5)
check(-1.5)
check(1.99)
check(-1.99)
check(123456789.5)`

func TestDirectELFFloatRoundingMatchesInterpreter(t *testing.T) {
	assertDirectKIRMatchesInterpreter(t, nativeFloatRoundProgram, "float-rounding")
}

func TestDirectPEFloatRoundingMatchesInterpreter(t *testing.T) {
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, nativeFloatRoundProgram, DefaultLimits())
	if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
		t.Fatalf("PE Float rounding = %q/%q/%d, want %q (%v)", nativeOut, nativeErr, status, out, diagnostic)
	}
}
