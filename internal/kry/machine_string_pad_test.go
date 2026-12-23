package kry

import (
	"fmt"
	"strings"
	"testing"
)

func stringPadCorpus() string {
	var source strings.Builder
	source.WriteString(`fn inspect(value: String, width: Int, fill: String) -> Nil {
    let a = string_pad_start(value, width, fill)
    let b = string_pad_end(value, width, fill)
    if is_ok(a) {
        println(hex_encode(string_to_bytes(result_unwrap(a))))
    } else {
        println(unwrap_or(result_error(a), "missing"))
    }
    if is_ok(b) {
        println(hex_encode(string_to_bytes(result_unwrap(b))))
    } else {
        println(unwrap_or(result_error(b), "missing"))
    }
}
`)
	for _, value := range []string{"", "abc", "é中👩", "a\x00b", "e\u0301"} {
		for _, width := range []int{-1, 0, 1, 3, 5, 9, 1000001} {
			for _, fill := range []string{"", "x", "ab", "é中👩", "\x00é"} {
				fmt.Fprintf(&source, "inspect(%s, %d, %s)\n", trimSourceString(value), width, trimSourceString(fill))
			}
		}
	}
	return source.String()
}

func TestDirectELFStringPadMatchesInterpreter(t *testing.T) {
	assertDirectKIRMatchesInterpreter(t, stringPadCorpus(), "string-pad")
}

func TestDirectPEStringPadMatchesInterpreter(t *testing.T) {
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, stringPadCorpus(), DefaultLimits())
	if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
		t.Fatalf("PE padding differs, output lengths %d/%d, stderr length %d, status %d, error %v", len(nativeOut), len(out), len(nativeErr), status, diagnostic)
	}
}

const stringPadBoundaryProgram = `fn mark(value: String) -> String {
    println(value)
    return value
}
fn width() -> Int {
    println("width")
    return 1000000
}
let padded = string_pad_start(mark("a"), width(), mark("é"))
let text = result_unwrap(padded)
println(len(text))
println(len(string_to_bytes(text)))
println(is_err(string_pad_end("", 1000001, "x")))
println(is_err(string_pad_start("already wide", 0, "")))`

func TestDirectELFStringPadBoundary(t *testing.T) {
	assertDirectKIRMatchesInterpreter(t, stringPadBoundaryProgram, "string-pad-boundary")
}

func TestDirectPEStringPadBoundary(t *testing.T) {
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, stringPadBoundaryProgram, DefaultLimits())
	if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
		t.Fatalf("PE padding boundary = %q/%q/%d, want %q (%v)", nativeOut, nativeErr, status, out, diagnostic)
	}
}
