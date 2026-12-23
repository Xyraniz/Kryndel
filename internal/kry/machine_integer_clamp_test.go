package kry

import "testing"

var integerClampPrograms = []struct{ name, source string }{
	{"sign", `println(sign(-99))
println(sign(0))
println(sign(99))
println(sign(-9223372036854775807 - 1))
println(sign(9223372036854775807))`},
	{"clamp", `println(clamp(-10, -5, 5))
println(clamp(-5, -5, 5))
println(clamp(0, -5, 5))
println(clamp(5, -5, 5))
println(clamp(10, -5, 5))
println(clamp(99, 3, 3))`},
	{"argument order", `fn mark(value: Int) -> Int {
    println(value)
    return value
}
println(clamp(mark(9), mark(-3), mark(4)))`},
	{"invalid bounds", `println(clamp(4, 5, 3))`},
}

func TestDirectELFIntegerClampMatchesInterpreter(t *testing.T) {
	for _, test := range integerClampPrograms {
		t.Run(test.name, func(t *testing.T) {
			assertDirectKIRMatchesInterpreter(t, test.source, "integer-clamp")
		})
	}
}

func TestDirectPEIntegerClampMatchesInterpreter(t *testing.T) {
	for _, test := range integerClampPrograms {
		t.Run(test.name, func(t *testing.T) {
			out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, test.source, DefaultLimits())
			if diagnostic != nil {
				if nativeOut != out || nativeErr != "kryndel: "+diagnostic.Message+"\n" || status != 1 {
					t.Fatalf("PE error output/stderr/status = %q/%q/%d, want %q (%v)", nativeOut, nativeErr, status, out, diagnostic)
				}
				return
			}
			if nativeOut != out || nativeErr != "" || status != 0 {
				t.Fatalf("PE output/stderr/status = %q/%q/%d, want %q (%v)", nativeOut, nativeErr, status, out, diagnostic)
			}
		})
	}
}

func TestDirectNumericCapabilitiesReportTypeLimits(t *testing.T) {
	for _, name := range []string{"abs", "min", "max", "sign", "clamp"} {
		for _, test := range []struct {
			format string
			target NativeTarget
		}{{"elf-direct", NativeTarget{OS: "linux", Arch: "amd64"}}, {"pe-direct", NativeTarget{OS: "windows", Arch: "amd64"}}} {
			if got := nativeBuiltinBackendStatus(name, test.format, test.target); got != "partial" {
				t.Errorf("%s %s capability = %s, want partial", test.format, name, got)
			}
		}
	}
}
