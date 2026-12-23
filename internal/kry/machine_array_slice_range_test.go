package kry

import "testing"

var arraySliceRangePrograms = []struct{ name, source string }{
	{"integers", `let values = [10, 20, 30, 40]
let middle = array_slice_range(values, 1, 3)
println(len(middle))
println(middle[0])
println(middle[1])
println(values[0])`},
	{"negative", `let values = ["a", "é", "中", "👩"]
let middle = array_slice_range(values, -3, -1)
println(len(middle))
println(middle[0])
println(middle[1])`},
	{"clamped", `let values = [true, false]
println(len(array_slice_range(values, -100, 100)))
println(len(array_slice_range(values, 2, 1)))
println(len(array_slice_range(values, 100, 200)))
println(len(array_slice_range(values, -100, -50)))`},
	{"empty", `let values: Array[Int] = []
println(len(array_slice_range(values, -1, 1)))`},
}

func TestDirectELFArraySliceRangeMatchesInterpreter(t *testing.T) {
	for _, test := range arraySliceRangePrograms {
		t.Run(test.name, func(t *testing.T) {
			assertDirectKIRMatchesInterpreter(t, test.source, "array-slice-range")
		})
	}
}

func TestDirectPEArraySliceRangeMatchesInterpreter(t *testing.T) {
	for _, test := range arraySliceRangePrograms {
		t.Run(test.name, func(t *testing.T) {
			out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, test.source, DefaultLimits())
			if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
				t.Fatalf("PE output/stderr/status = %q/%q/%d, want %q with no error (%v)", nativeOut, nativeErr, status, out, diagnostic)
			}
		})
	}
}
