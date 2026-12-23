package kry

import (
	"fmt"
	"testing"
)

var base64EncodePrograms = []struct{ name, source string }{
	{"RFC vectors", `println(base64_encode(string_to_bytes("")))
println(base64_encode(string_to_bytes("f")))
println(base64_encode(string_to_bytes("fo")))
println(base64_encode(string_to_bytes("foo")))
println(base64_encode(string_to_bytes("foob")))
println(base64_encode(string_to_bytes("fooba")))
println(base64_encode(string_to_bytes("foobar")))`},
	{"binary", `println(base64_encode(bytes([0, 255, 254, 253, 128, 127, 1, 2, 3, 250])))`},
	{"unicode and reuse", `let data = string_to_bytes("café 中👩")
let encoded = base64_encode(data)
println(encoded)
println(base64_encode(data))
println(encoded)`},
}

func TestDirectELFBase64EncodeMatchesInterpreter(t *testing.T) {
	for _, test := range base64EncodePrograms {
		t.Run(test.name, func(t *testing.T) {
			assertDirectKIRMatchesInterpreter(t, test.source, "base64-encode")
		})
	}
}

func TestDirectPEBase64EncodeMatchesInterpreter(t *testing.T) {
	for _, test := range base64EncodePrograms {
		t.Run(test.name, func(t *testing.T) {
			out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, test.source, DefaultLimits())
			if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
				t.Fatalf("PE output/stderr/status = %q/%q/%d, want %q with no error (%v)", nativeOut, nativeErr, status, out, diagnostic)
			}
		})
	}
}

func base64DecodePrograms() []struct{ name, source string } {
	var programs []struct{ name, source string }
	for _, input := range []string{"", "Zg==", "Zm8=", "Zm9v", "Zm9vYmFy", "AP/+/YB/AQID+g==", "AB==", "AAB=", "Z\r\ng=\n=\r\n", "\r\n", "Zg", "Zg=", "Zg===", "Zg==A", "=AAA", "A=AA", "AA=A", "AAA!", "AA-_", "éAAA", "AAAA\nAA=="} {
		source := fmt.Sprintf(`let value = base64_decode(%q)
println(is_ok(value))
if is_ok(value) { println(hex_encode(result_unwrap(value))) }
if is_err(value) { println(unwrap_or(result_error(value), "missing")) }`, input)
		programs = append(programs, struct{ name, source string }{fmt.Sprintf("input %q", input), source})
	}
	return programs
}

func TestDirectELFBase64DecodeMatchesInterpreter(t *testing.T) {
	for _, test := range base64DecodePrograms() {
		t.Run(test.name, func(t *testing.T) {
			assertDirectKIRMatchesInterpreter(t, test.source, "base64-decode")
		})
	}
}

func TestDirectPEBase64DecodeMatchesInterpreter(t *testing.T) {
	for _, test := range base64DecodePrograms() {
		t.Run(test.name, func(t *testing.T) {
			out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, test.source, DefaultLimits())
			if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
				t.Fatalf("PE output/stderr/status = %q/%q/%d, want %q with no error (%v)", nativeOut, nativeErr, status, out, diagnostic)
			}
		})
	}
}
