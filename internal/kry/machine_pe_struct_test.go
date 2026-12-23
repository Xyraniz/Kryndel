package kry

import "testing"

const nativeStructProgram = `enum State { Ready, Waiting }
struct Point { x: Int, label: String }
struct Entry { point: Point, state: State, active: Bool }
fn label_of(entry: Entry) -> String { return entry.point.label }
let point = Point{label: "é🙂", x: 17}
let entry = Entry{active: true, state: State::Waiting, point: point}
println(point.x)
println(label_of(entry))
println(entry.point.x)
println(entry.active)
match entry.state { State::Ready => { println("ready") } State::Waiting => { println("waiting") } }
let mut current = point
current = Point{x: 5, label: "next"}
println(current.label)
println(point.label)`

func TestDirectELFStructMatchesInterpreter(t *testing.T) {
	assertDirectKIRMatchesInterpreter(t, nativeStructProgram, "struct")
}

func TestDirectPEStructMatchesInterpreter(t *testing.T) {
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, nativeStructProgram, DefaultLimits())
	if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
		t.Fatalf("PE struct = %q/%q/%d, want %q (%v)", nativeOut, nativeErr, status, out, diagnostic)
	}
}
