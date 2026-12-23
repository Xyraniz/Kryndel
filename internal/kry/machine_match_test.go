package kry

import "testing"

const nativeMatchProgram = `fn select_value(value: Int) -> Int {
    match value {
        0 => { return 11 }
        7 => { return 22 }
        _ => { return 33 }
    }
}
println(select_value(0))
println(select_value(7))
println(select_value(99))
fn observed() -> Int {
    println("evaluated")
    return 7
}
match observed() { 1 => { println("bad") } 7 => { println("once") } _ => { println("bad") } }
match true { false => { println("bad") } true => { println("yes") } }
match nil { nil => { println("nil") } }
match "é🙂abcdef" {
    "é🙂abcdeg" => { println("bad") }
    "é🙂abcdef" => { println("unicode") }
    _ => { println("other") }
}
let present: Option[Int] = some(42)
let absent: Option[Int] = none()
match present {
    some(value) => {
        match value { 42 => { println(value) } _ => { println("bad") } }
    }
    none => { println("bad") }
}
match absent { some(value) => { println(value) } none => { println("empty") } }
match absent { nil => { println("nil option") } _ => { println("bad") } }
let success: Result[Int, String] = ok(13)
let failure: Result[Int, String] = err("failure")
match success { ok(value) => { println(value) } err(problem) => { println(problem) } }
match failure { ok(value) => { println(value) } err(problem) => { println(problem) } }
let mut index = 0
while index < 5 {
    index = index + 1
    match index {
        2 => { continue }
        4 => { break }
        _ => { println(index) }
    }
}`

func TestDirectELFMatchMatchesInterpreter(t *testing.T) {
	assertDirectKIRMatchesInterpreter(t, nativeMatchProgram, "match")
}

func TestDirectPEMatchMatchesInterpreter(t *testing.T) {
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, nativeMatchProgram, DefaultLimits())
	if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
		t.Fatalf("PE match = %q/%q/%d, want %q (%v)", nativeOut, nativeErr, status, out, diagnostic)
	}
}
