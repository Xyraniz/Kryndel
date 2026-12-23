package kry

import (
	"strings"
	"testing"
)

const nativeEnumProgram = `enum State { Ready, Waiting, Done }
fn select_state(value: State) -> Int {
    match value {
        State::Ready => { return 10 }
        State::Waiting => { return 20 }
        State::Done => { return 30 }
    }
}
let first = State::Ready
let second = State::Waiting
let third = State::Done
println(select_state(first))
println(select_state(second))
println(select_state(third))
println(first == State::Ready)
println(first != second)
println(third == second)
println(first)
println(second)
println(str(third))
let wrapped: Option[State] = some(second)
match wrapped {
    some(value) => { println(select_state(value)) }
    none => { println(0) }
}`

func TestDirectELFEnumMatchesInterpreter(t *testing.T) {
	assertDirectKIRMatchesInterpreter(t, nativeEnumProgram, "enum")
}

func TestDirectPEEnumMatchesInterpreter(t *testing.T) {
	source, _, _ := strings.Cut(nativeEnumProgram, "let wrapped:")
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, source, DefaultLimits())
	if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
		t.Fatalf("PE enum = %q/%q/%d, want %q (%v)", nativeOut, nativeErr, status, out, diagnostic)
	}
}
