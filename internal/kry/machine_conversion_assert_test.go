package kry

import "testing"

func conversionAssertionPrograms() []struct{ name, source string } {
	return []struct{ name, source string }{
		{"conversions", `println(int("0"))
println(int("+42"))
println(int("-42"))
println(int("-9223372036854775808"))
println(int("9223372036854775807"))
println(int(true))
println(int(false))
println(int(u8(255)))
println(int(u64(9223372036854775807)))`},
		{"assertions", `fn mark(value: String) -> String { println(value); return value }
assert(true)
assert_eq(42, 42)
assert_eq(u8(255), u8(255))
assert_eq(false, false)
assert_eq(mark("café\x00中"), mark("café\x00中"))
println(1)`},
		{"nested calls", `fn parse(value: String) -> Int { return int(value) }
fn equal(a: String, b: String) -> Bool { assert_eq(a, b); return true }
println(min(parse("-37"), parse("+12")))
println(equal("12345678901234567", "12345678901234567"))
assert_eq(parse(str(42)), 42)`},
		{"empty string", `println(int(""))`},
		{"sign only", `println(int("+"))`},
		{"invalid digit", `println(int("12x"))`},
		{"positive overflow", `println(int("9223372036854775808"))`},
		{"negative overflow", `println(int("-9223372036854775809"))`},
		{"unsigned overflow", `let high: UInt64 = u64(9223372036854775807) + u64(1)
println(int(high))`},
		{"false assertion", `assert(false)
println(1)`},
		{"unequal strings", `assert_eq("abc", "abd")
println(1)`},
		{"unequal integers", `assert_eq(-1, 1)
println(1)`},
	}
}

func TestDirectELFConversionsAndAssertionsMatchInterpreter(t *testing.T) {
	for _, test := range conversionAssertionPrograms() {
		t.Run(test.name, func(t *testing.T) {
			assertDirectKIRMatchesInterpreter(t, test.source, "conversions-assertions")
		})
	}
}

func TestDirectPEConversionsAndAssertionsMatchInterpreter(t *testing.T) {
	for _, test := range conversionAssertionPrograms() {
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
