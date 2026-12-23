package kry

import (
	"strconv"
	"strings"
	"testing"
)

const nativeFloatArrayProgram = `let values: Array[Float] = [-2.5, 0.0, 1.25, 7.5]
let extended = array_push(values, -0.0)
println(len(extended))
println(values[0] < 0.0)
println(array_contains(values, -0.0))
println(array_contains(values, 3.0))
println(unwrap_or(array_index_of(values, -0.0), -1))
println(unwrap_or(array_get(values, 2), 0.0) == 1.25)
println(unwrap_or(array_pop(extended), 1.0) == 0.0)
let joined = array_concat(values, extended)
println(len(joined))
println(joined[7] == 0.0)`

const nativeFloatSortProgram = `let empty: Array[Float] = []
let values: Array[Float] = [7.5, -2.5, 0.0, -0.0, 1.25, -12.0, 7.5, 0.125, -0.5]
let sorted = array_sort(values)
println(len(array_sort(empty)))
println(values[0] == 7.5)
let mut i = 1
while i < len(sorted) {
    println(sorted[i - 1] <= sorted[i])
    i = i + 1
}
println(sorted[0] == -12.0)
println(sorted[8] == 7.5)`

func TestDirectELFFloatArrayMatchesInterpreter(t *testing.T) {
	assertDirectKIRMatchesInterpreter(t, nativeFloatArrayProgram, "float-array")
}

func TestDirectPEFloatArrayMatchesInterpreter(t *testing.T) {
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, nativeFloatArrayProgram, DefaultLimits())
	if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
		t.Fatalf("PE Float array = %q/%q/%d, want %q (%v)", nativeOut, nativeErr, status, out, diagnostic)
	}
}

func TestDirectELFFloatSortMatchesInterpreter(t *testing.T) {
	assertDirectKIRMatchesInterpreter(t, nativeFloatSortProgram, "float-sort")
}

func TestDirectPEFloatSortMatchesInterpreter(t *testing.T) {
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, nativeFloatSortProgram, DefaultLimits())
	if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
		t.Fatalf("PE Float sort = %q/%q/%d, want %q (%v)", nativeOut, nativeErr, status, out, diagnostic)
	}
}

func floatSortCorpus() string {
	var source strings.Builder
	source.WriteString("let values: Array[Float] = [")
	for i := 0; i < 257; i++ {
		if i > 0 {
			source.WriteString(",")
		}
		value := float64((i*7919)%101-50) / 8
		source.WriteString(strconv.FormatFloat(value, 'f', 3, 64))
	}
	source.WriteString(`]
let sorted = array_sort(values)
let mut i = 0
while i < len(sorted) {
    println(int(sorted[i] * 1000.0))
    i = i + 1
}`)
	return source.String()
}

func TestDirectELFFloatSortCorpus(t *testing.T) {
	assertDirectKIRMatchesInterpreter(t, floatSortCorpus(), "float-sort-corpus")
}

func TestDirectPEFloatSortCorpus(t *testing.T) {
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, floatSortCorpus(), DefaultLimits())
	if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
		t.Fatalf("PE Float sort corpus differs from the interpreter, status %d, stderr %q, diagnostic %v", status, nativeErr, diagnostic)
	}
}
