package kry

import "testing"

var stringCodepointPrograms = []struct{ name, source string }{
	{"empty", `let points = codepoints("")
println(len(points))`},
	{"ascii and zero", `let points = codepoints("a\x00Z")
println(len(points))
println(points[0])
println(points[1])
println(points[2])`},
	{"unicode", `let points = codepoints("é中👩é")
println(len(points))
println(points[0])
println(points[1])
println(points[2])
println(points[3])
println(points[4])`},
	{"boundaries", "let points = codepoints(\"\u007f\u0080\u07ff\u0800\ud7ff\ue000\uffff\U00010000\U0010ffff\")\n" +
		"println(len(points))\nprintln(points[0])\nprintln(points[1])\nprintln(points[2])\nprintln(points[3])\nprintln(points[4])\nprintln(points[5])\nprintln(points[6])\nprintln(points[7])\nprintln(points[8])"},
}

func TestDirectELFStringCodepointsMatchesInterpreter(t *testing.T) {
	for _, test := range stringCodepointPrograms {
		t.Run(test.name, func(t *testing.T) {
			assertDirectKIRMatchesInterpreter(t, test.source, "string-codepoints")
		})
	}
}

func TestDirectPEStringCodepointsMatchesInterpreter(t *testing.T) {
	for _, test := range stringCodepointPrograms {
		t.Run(test.name, func(t *testing.T) {
			out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, test.source, DefaultLimits())
			if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
				t.Fatalf("PE output/stderr/status = %q/%q/%d, want %q with no error (%v)", nativeOut, nativeErr, status, out, diagnostic)
			}
		})
	}
}
