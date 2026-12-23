package kry

import "testing"

const nativeSubstringProgram = `let text = "aá🙂z"
match substring(text, 0, 4) { ok(value) => { println(value) } err(problem) => { println(problem) } }
match substring(text, 1, 2) { ok(value) => { println(value) } err(problem) => { println(problem) } }
match substring(text, 4, 0) { ok(value) => { println(value == "") } err(problem) => { println(problem) } }
match substring("", 0, 0) { ok(value) => { println(value == "") } err(problem) => { println(problem) } }
match substring(text, -1, 1) { ok(value) => { println(value) } err(problem) => { println(problem) } }
match substring(text, 0, -1) { ok(value) => { println(value) } err(problem) => { println(problem) } }
match substring(text, 5, 0) { ok(value) => { println(value) } err(problem) => { println(problem) } }
match substring(text, 3, 2) { ok(value) => { println(value) } err(problem) => { println(problem) } }
match substring(text, 9223372036854775807, 1) { ok(value) => { println(value) } err(problem) => { println(problem) } }`

func TestDirectELFSubstringMatchesInterpreter(t *testing.T) {
	assertDirectKIRMatchesInterpreter(t, nativeSubstringProgram, "substring")
}

func TestDirectPESubstringMatchesInterpreter(t *testing.T) {
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, nativeSubstringProgram, DefaultLimits())
	if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
		t.Fatalf("PE substring = %q/%q/%d, want %q (%v)", nativeOut, nativeErr, status, out, diagnostic)
	}
}
