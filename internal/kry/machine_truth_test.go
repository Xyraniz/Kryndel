package kry

import "testing"

const truthConversionProgram = `
println(bool(0))
println(bool(-1))
println(bool(1))
println(bool(u64(0)))
println(bool(u64(1)))
println(bool(false))
println(bool(true))
println(bool(""))
println(bool("\\0"))
println(bool("é"))
println(bool(string_to_bytes("")))
println(bool(string_to_bytes("é")))
let empty: Array[Int] = []
println(bool(empty))
println(bool([0]))
`

func TestDirectELFTruthConversionMatchesInterpreter(t *testing.T) {
	assertDirectKIRMatchesInterpreter(t, truthConversionProgram, "truth-conversion")
}

func TestDirectPETruthConversionMatchesInterpreter(t *testing.T) {
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, truthConversionProgram, DefaultLimits())
	if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
		t.Fatalf("PE truth conversion = %q/%q/%d, want %q (%v)", nativeOut, nativeErr, status, out, diagnostic)
	}
}
