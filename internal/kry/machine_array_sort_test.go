package kry

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

func arraySortPrograms() []struct{ name, source string } {
	var corpus strings.Builder
	random := rand.New(rand.NewSource(42))
	corpus.WriteString("let original: Array[Int] = [")
	for index := 0; index < 127; index++ {
		if index != 0 {
			corpus.WriteString(",")
		}
		fmt.Fprint(&corpus, random.Intn(61)-30)
	}
	corpus.WriteString("]\nlet sorted: Array[Int] = array_sort(original)\n")
	for index := 0; index < 127; index++ {
		fmt.Fprintf(&corpus, "println(sorted[%d])\n", index)
	}
	return []struct{ name, source string }{
		{"empty and singleton", `let empty: Array[Int] = []
println(len(array_sort(empty)))
println(array_sort([7])[0])`},
		{"signed and immutable", `let original: Array[Int] = [7, -3, 0, 7, -9223372036854775807 - 1, 9223372036854775807]
let sorted: Array[Int] = array_sort(original)
println(original[0])
println(sorted[0])
println(sorted[1])
println(sorted[2])
println(sorted[3])
println(sorted[4])
println(sorted[5])`},
		{"unsigned", `let high: UInt64 = u64(9223372036854775807) + u64(1)
let sorted: Array[UInt64] = array_sort([high, u64(9), u64(0), high])
println(sorted[0])
println(sorted[1])
println(sorted[2])
println(sorted[3])`},
		{"strings", `let sorted: Array[String] = array_sort(["中", "a", "aa", "", "é", "a", "a\x00", "👩"])
println(sorted[0])
println(sorted[1])
println(sorted[2])
println(sorted[3])
println(sorted[4])
println(sorted[5])
println(sorted[6])
println(sorted[7])`},
		{"random integers", corpus.String()},
	}
}

func TestDirectELFArraySortMatchesInterpreter(t *testing.T) {
	for _, test := range arraySortPrograms() {
		t.Run(test.name, func(t *testing.T) {
			assertDirectKIRMatchesInterpreter(t, test.source, "array-sort")
		})
	}
}

func TestDirectPEArraySortMatchesInterpreter(t *testing.T) {
	for _, test := range arraySortPrograms() {
		t.Run(test.name, func(t *testing.T) {
			out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, test.source, DefaultLimits())
			wantStatus, wantErr := 0, ""
			if diagnostic != nil {
				wantStatus, wantErr = 1, "kryndel: "+diagnostic.Message+"\n"
			}
			if nativeOut != out || nativeErr != wantErr || status != wantStatus {
				t.Fatalf("PE output/stderr/status = %q/%q/%d, want %q/%q/%d", nativeOut, nativeErr, status, out, wantErr, wantStatus)
			}
		})
	}
}
