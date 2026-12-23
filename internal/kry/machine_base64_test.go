package kry

import (
	"encoding/base64"
	"fmt"
	"math/rand"
	"strings"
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

func base64URLPrograms() []struct{ name, source string } {
	programs := []struct{ name, source string }{{"encode", `println(base64url_encode(string_to_bytes("")))
println(base64url_encode(string_to_bytes("f")))
println(base64url_encode(string_to_bytes("fo")))
println(base64url_encode(string_to_bytes("foo")))
println(base64url_encode(bytes([0, 251, 255, 254, 128])))
println(base64url_encode(string_to_bytes("café 中👩")))`}}
	for _, input := range []string{"", "Zg", "Zg==", "Zm8", "Zm8=", "Zm9v", "APv//g==", "APv__oA", "APv__oA=", "AB", "AAB", "Z\r\ng", "Zg=\n=", "A", "Zg=", "Zg===", "Zg==A", "AA+_", "AA/_", "_", "éAAA"} {
		source := fmt.Sprintf(`let value = base64url_decode(%q)
println(is_ok(value))
if is_ok(value) { println(hex_encode(result_unwrap(value))) }
if is_err(value) { println(unwrap_or(result_error(value), "missing")) }`, input)
		programs = append(programs, struct{ name, source string }{fmt.Sprintf("input %q", input), source})
	}
	return programs
}

func TestDirectELFBase64URLMatchesInterpreter(t *testing.T) {
	for _, test := range base64URLPrograms() {
		t.Run(test.name, func(t *testing.T) {
			assertDirectKIRMatchesInterpreter(t, test.source, "base64url")
		})
	}
}

func TestDirectPEBase64URLMatchesInterpreter(t *testing.T) {
	for _, test := range base64URLPrograms() {
		t.Run(test.name, func(t *testing.T) {
			out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, test.source, DefaultLimits())
			if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
				t.Fatalf("PE output/stderr/status = %q/%q/%d, want %q with no error (%v)", nativeOut, nativeErr, status, out, diagnostic)
			}
		})
	}
}

func base64DifferentialCorpus(url bool) string {
	random := rand.New(rand.NewSource(42))
	encoding, builtin := base64.StdEncoding, "base64_decode"
	if url {
		encoding, builtin = base64.RawURLEncoding, "base64url_decode"
	}
	var source strings.Builder
	for index := 0; index < 80; index++ {
		data := make([]byte, random.Intn(13))
		_, _ = random.Read(data)
		input := encoding.EncodeToString(data)
		if index%3 == 1 && len(input) > 0 {
			position := random.Intn(len(input))
			input = input[:position] + "!" + input[position+1:]
		} else if index%3 == 2 {
			position := random.Intn(len(input) + 1)
			input = input[:position] + "\r\n" + input[position:]
		}
		fmt.Fprintf(&source, "let value%d = %s(%q)\n", index, builtin, input)
		fmt.Fprintf(&source, "if is_ok(value%d) { println(hex_encode(result_unwrap(value%d))) } else { println(unwrap_or(result_error(value%d), \"missing\")) }\n", index, index, index)
	}
	return source.String()
}

func TestDirectELFBase64CorpusMatchesInterpreter(t *testing.T) {
	for _, url := range []bool{false, true} {
		t.Run(fmt.Sprintf("url=%t", url), func(t *testing.T) {
			assertDirectKIRMatchesInterpreter(t, base64DifferentialCorpus(url), "base64-corpus")
		})
	}
}

func TestDirectPEBase64CorpusMatchesInterpreter(t *testing.T) {
	for _, url := range []bool{false, true} {
		t.Run(fmt.Sprintf("url=%t", url), func(t *testing.T) {
			out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, base64DifferentialCorpus(url), DefaultLimits())
			if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
				t.Fatalf("PE corpus differs from interpreter, stderr=%q status=%d diagnostic=%v", nativeErr, status, diagnostic)
			}
		})
	}
}
