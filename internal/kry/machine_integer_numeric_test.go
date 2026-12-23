package kry

import "testing"

func integerNumericPrograms() []struct{ name, source string } {
	return []struct{ name, source string }{
		{"signed boundaries", `let mut low: Int = -9223372036854775807
low = low - 1
println(abs(-9223372036854775807))
println(abs(0))
println(abs(42))
println(min(low, 9223372036854775807))
println(max(low, 9223372036854775807))
println(min(-3, -7))
println(max(-3, -7))
println(min(5, 5))
println(max(5, 5))`},
		{"unsigned widths", `println(abs(u8(255)))
println(min(u8(2), u8(255)))
println(max(u16(65535), u16(1)))
println(min(u32(4294967295), u32(0)))
let high: UInt64 = u64(9223372036854775807) + u64(1)
println(abs(high))
println(min(high, u64(1)))
println(max(high, u64(1)))
println(min(high, high))`},
		{"evaluation order", `fn mark(value: Int) -> Int { println(value); return value }
println(min(mark(7), mark(-2)))
println(max(mark(-8), mark(4)))
println(abs(mark(-3)))`},
		{"absolute overflow", `let mut low: Int = -9223372036854775807
low = low - 1
println(abs(low))
println(99)`},
	}
}

func TestDirectELFIntegerNumericMatchesInterpreter(t *testing.T) {
	for _, test := range integerNumericPrograms() {
		t.Run(test.name, func(t *testing.T) {
			assertDirectKIRMatchesInterpreter(t, test.source, "integer-numeric")
		})
	}
}

func TestDirectPEIntegerNumericMatchesInterpreter(t *testing.T) {
	for _, test := range integerNumericPrograms() {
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
