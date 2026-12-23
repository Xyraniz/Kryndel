package kry

import (
	"strings"
	"testing"
)

const nativeStringCharsProgram = `let empty = string_chars("")
println(len(empty))
let chars = string_chars("Aé中🙂é")
println(len(chars))
for character in chars { println(character) }
println(chars[3] == "🙂")
println(string_chars("aa")[1] == "a")`

func stringCharsCorpus() string {
	text := strings.Repeat("aé中🙂é", 64)
	return `let chars = string_chars("` + text + `")
let mut i = 0
while i < len(chars) {
    print(chars[i])
    i = i + 1
}
println("")`
}

func TestDirectELFStringCharsMatchesInterpreter(t *testing.T) {
	assertDirectKIRMatchesInterpreter(t, nativeStringCharsProgram, "string-chars")
	assertDirectKIRMatchesInterpreter(t, stringCharsCorpus(), "string-chars-corpus")
}

func TestDirectPEStringCharsMatchesInterpreter(t *testing.T) {
	for _, source := range []string{nativeStringCharsProgram, stringCharsCorpus()} {
		out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, source, DefaultLimits())
		if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
			t.Fatalf("PE string_chars = %q/%q/%d, want %q (%v)", nativeOut, nativeErr, status, out, diagnostic)
		}
	}
}
