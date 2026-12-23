package kry

import "testing"

const nativeFloatMathProgram = `fn numeric(n: Int) -> Float { return sqrt(float(n)) }
println(numeric(81) == 9.0)
println(sqrt(2.25) == 1.5)
println(abs(-3.5) == 3.5)
println(min(-2.0, 1.0) == -2.0)
println(max(-2.0, 1.0) == 1.0)
println(min(0.0, -0.0) == 0.0)
println(int(-3.75) == -3)
println(int(3.75) == 3)
println(int(-9223372036854775808.0) == -9223372036854775808)
println(bool(-0.0))
println(bool(0.25))`

func TestDirectELFFloatMathMatchesInterpreter(t *testing.T) {
	assertDirectKIRMatchesInterpreter(t, nativeFloatMathProgram, "float-math")
}

func TestDirectPEFloatMathMatchesInterpreter(t *testing.T) {
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, nativeFloatMathProgram, DefaultLimits())
	if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
		t.Fatalf("PE float math = %q/%q/%d, want %q (%v)", nativeOut, nativeErr, status, out, diagnostic)
	}
}

func TestDirectELFFloatFailuresMatchInterpreter(t *testing.T) {
	for _, source := range []string{
		`let x = 0.0; println(1.0 / -x == 0.0)`,
		`let x = 100000000000000000000.0; let y = x*x; let z = y*y; println((z*z)*(z*z) == 0.0)`,
		`let x = -1.0; println(sqrt(x) == 0.0)`,
		`let x = 9223372036854775808.0; println(int(x))`,
		`let x = -18446744073709551616.0; println(int(x))`,
	} {
		t.Run(source, func(t *testing.T) { assertDirectKIRMatchesInterpreter(t, source, "float-failure") })
	}
}

func TestDirectPEFloatFailures(t *testing.T) {
	for _, source := range []string{
		`let x = 0.0; println(1.0 / -x == 0.0)`,
		`let x = 100000000000000000000.0; let y = x*x; let z = y*y; println((z*z)*(z*z) == 0.0)`,
		`let x = -1.0; println(sqrt(x) == 0.0)`,
		`let x = 9223372036854775808.0; println(int(x))`,
	} {
		t.Run(source, func(t *testing.T) {
			_, diagnostic, output, _, status := runDirectPEBuiltinOutcome(t, source, DefaultLimits())
			if diagnostic == nil || output != "" || status == 0 {
				t.Fatalf("PE should fail at runtime, got %q/%d (%v)", output, status, diagnostic)
			}
		})
	}
}
