package kry

import (
	"fmt"
	"strings"
	"testing"
)

func stringReplaceCorpus() string {
	var source strings.Builder
	source.WriteString(`fn inspect(text: String, old: String, replacement: String) -> Nil {
    println(hex_encode(string_to_bytes(replace(text, old, replacement))))
}
`)
	values := []string{"", "a", "aa", "aaa", "ababa", "banana", "é中👩", "ééa", "a\x00b\x00", "\n\r\n"}
	for _, value := range values {
		for _, old := range []string{"", "a", "aa", "ab", "é", "中", "\x00", "\n", "missing"} {
			for _, replacement := range []string{"", "X", "é中", "\x00"} {
				fmt.Fprintf(&source, "inspect(%s, %s, %s)\n", trimSourceString(value), trimSourceString(old), trimSourceString(replacement))
			}
		}
	}
	return source.String()
}

func TestDirectELFStringReplaceMatchesInterpreter(t *testing.T) {
	assertDirectKIRMatchesInterpreter(t, stringReplaceCorpus(), "string-replace")
}

func TestDirectPEStringReplaceMatchesInterpreter(t *testing.T) {
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, stringReplaceCorpus(), DefaultLimits())
	if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
		t.Fatalf("PE replace differs, output lengths %d/%d, stderr length %d, status %d, error %v", len(nativeOut), len(out), len(nativeErr), status, diagnostic)
	}
}

func TestDirectPEStringReplaceArgumentOrder(t *testing.T) {
	source := `fn mark(value: String) -> String {
    println(value)
    return value
}
println(replace(mark("aba"), mark("a"), mark("é")))`
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, source, DefaultLimits())
	if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
		t.Fatalf("PE replace argument order = %q/%q/%d, want %q (%v)", nativeOut, nativeErr, status, out, diagnostic)
	}
}
