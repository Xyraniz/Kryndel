package kry

import "testing"

const nativeSetProgram = `fn inspect(s: Set[String]) -> Nil {
    println(set_len(s))
    println(len(s))
    let items = set_to_array(s)
    let mut i = 0
    while i < len(items) {
        println(items[i])
        i = i + 1
    }
}
let empty: Set[String] = |{}|
let original: Set[String] = |{"é", "b", "é", "👩"}|
let added = set_insert(original, "c")
let duplicate = set_insert(added, "b")
inspect(empty)
inspect(original)
inspect(added)
inspect(duplicate)
inspect(set_remove(added, "é"))
inspect(set_remove(added, "c"))
inspect(set_remove(added, "missing"))
println(set_contains(original, "é"))
println(set_contains(original, "c"))
let numbers: Set[Int] = |{1, 2, 1, 3}|
println(set_contains(set_remove(numbers, 2), 2))
println(set_len(set_insert(numbers, 4)))`

func TestDirectELFSetOperationsMatchInterpreter(t *testing.T) {
	assertDirectKIRMatchesInterpreter(t, nativeSetProgram, "set-operations")
}

func TestDirectPESetOperationsMatchInterpreter(t *testing.T) {
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, nativeSetProgram, DefaultLimits())
	if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
		t.Fatalf("PE set operations = %q/%q/%d, want %q (%v)", nativeOut, nativeErr, status, out, diagnostic)
	}
}

func TestDirectSetLiteralCases(t *testing.T) {
	for _, source := range []string{
		`let s: Set[Int] = |{}|; println(set_len(s))`,
		`let s: Set[Int] = |{1}|; println(set_len(s))`,
		`let s: Set[Int] = |{1, 2, 1}|; println(set_len(s))`,
		`let s: Set[String] = |{"a", "b", "a"}|; println(set_contains(s, "a"))`,
		`let s: Set[Int] = |{1, 2}|; println(set_len(set_insert(s, 3)))`,
		`let s: Set[Int] = |{1, 2}|; println(set_len(set_remove(s, 1)))`,
	} {
		t.Run(source, func(t *testing.T) {
			assertDirectKIRMatchesInterpreter(t, source, "set-case")
		})
	}
}
