package kry

import "testing"

const nativeForProgram = `let mut total = 0
let values = [1, 2, 3, 4, 5]
for value in values {
    if value == 2 { continue }
    if value == 5 { break }
    for factor in [2, 3] {
        total = total + value * factor
    }
}
println(total)
let empty: Array[Int] = []
for value in empty { println(value) }
for word in ["é", "🙂"] { println(word) }`

func TestDirectELFForArrayMatchesInterpreter(t *testing.T) {
	assertDirectKIRMatchesInterpreter(t, nativeForProgram, "for-array")
}

func TestDirectPEForArrayMatchesInterpreter(t *testing.T) {
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, nativeForProgram, DefaultLimits())
	if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
		t.Fatalf("PE for array = %q/%q/%d, want %q (%v)", nativeOut, nativeErr, status, out, diagnostic)
	}
}
