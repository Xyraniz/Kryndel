package kry

import "testing"

const nativeContainerTruthProgram = `let absent: Option[Int] = none()
let present: Option[Int] = some(0)
let success: Result[Int, String] = ok(0)
let failure: Result[Int, String] = err("")
let empty_map: Map[String, Int] = {}
let empty_set: Set[Int] = |{}|
println(bool(absent))
println(bool(present))
println(bool(success))
println(bool(failure))
println(bool(empty_map))
println(bool(empty_set))
println(bool(some(false)))`

func TestDirectELFContainerTruthMatchesInterpreter(t *testing.T) {
	assertDirectKIRMatchesInterpreter(t, nativeContainerTruthProgram, "container-truth")
}

func TestDirectPEContainerTruthMatchesInterpreter(t *testing.T) {
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, nativeContainerTruthProgram, DefaultLimits())
	if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
		t.Fatalf("PE container truth = %q/%q/%d, want %q (%v)", nativeOut, nativeErr, status, out, diagnostic)
	}
}
