package kry

import "testing"

const nativeUnsafeBlockProgram = `fn choose(value: Int) -> Int { return value + 1 }
let mut index = 0
while index < 5 {
    index = index + 1
    unsafe {
        let value = choose(index)
        if index == 2 { continue }
        if index == 4 { break }
        println(value)
    }
}
println(index)`

func TestDirectELFUnsafeBlockMatchesInterpreter(t *testing.T) {
	assertDirectKIRMatchesInterpreter(t, nativeUnsafeBlockProgram, "unsafe-block")
}

func TestDirectPEUnsafeBlockMatchesInterpreter(t *testing.T) {
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, nativeUnsafeBlockProgram, DefaultLimits())
	if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
		t.Fatalf("PE unsafe block = %q/%q/%d, want %q (%v)", nativeOut, nativeErr, status, out, diagnostic)
	}
}
