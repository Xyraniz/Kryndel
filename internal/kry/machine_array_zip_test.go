package kry

import "testing"

const arrayZipProgram = `fn inspect(a: Array[Int], b: Array[Int]) -> Nil {
    let pairs = array_zip(a, b)
    println(len(pairs))
    let mut i = 0
    while i < len(pairs) {
        println(len(pairs[i]))
        println(pairs[i][0])
        println(pairs[i][1])
        i = i + 1
    }
}
let empty: Array[Int] = []
inspect(empty, [1])
inspect([1], empty)
inspect([1, 2, 3], [4, 5])
inspect([8], [9, 10])
let words = array_zip(["é", "中"], ["👩", "x"])
println(words[0][0])
println(words[0][1])
println(words[1][0])
println(words[1][1])
let nested = array_zip([[1], [2]], [[3], [4]])
println(nested[1][0][0])
println(nested[1][1][0])`

func TestDirectELFArrayZipMatchesInterpreter(t *testing.T) {
	assertDirectKIRMatchesInterpreter(t, arrayZipProgram, "array-zip")
}

func TestDirectPEArrayZipMatchesInterpreter(t *testing.T) {
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, arrayZipProgram, DefaultLimits())
	if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
		t.Fatalf("PE array zip = %q/%q/%d, want %q (%v)", nativeOut, nativeErr, status, out, diagnostic)
	}
}
