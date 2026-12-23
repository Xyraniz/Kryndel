package kry

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

var stringLinesPrograms = []struct{ name, source string }{
	{"empty", `let lines = string_lines("")
println(len(lines))
println("[" + lines[0] + "]")`},
	{"lines", `let lines = string_lines("one\ntwo\nthree")
println(len(lines))
println(lines[0])
println(lines[1])
println(lines[2])`},
	{"empty lines", `let lines = string_lines("\n\nabc\n")
println(len(lines))
println("[" + lines[0] + "]")
println("[" + lines[1] + "]")
println("[" + lines[2] + "]")
println("[" + lines[3] + "]")`},
	{"unicode and carriage return", `let lines = string_lines("é\r\n中👩\x00z\n")
println(len(lines))
println("[" + lines[0] + "]")
println("[" + lines[1] + "]")
println("[" + lines[2] + "]")`},
	{"reuse", `let lines = string_lines("first\nsecond")
println(array_join(lines, "|"))
println(array_join(lines, ","))
println(lines[1])`},
}

func TestDirectELFStringLinesMatchesInterpreter(t *testing.T) {
	for _, test := range stringLinesPrograms {
		t.Run(test.name, func(t *testing.T) {
			assertDirectKIRMatchesInterpreter(t, test.source, "string-lines")
		})
	}
}

func TestDirectPEStringLinesMatchesInterpreter(t *testing.T) {
	for _, test := range stringLinesPrograms {
		t.Run(test.name, func(t *testing.T) {
			out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, test.source, DefaultLimits())
			if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
				t.Fatalf("PE output/stderr/status = %q/%q/%d, want %q with no error (%v)", nativeOut, nativeErr, status, out, diagnostic)
			}
		})
	}
}

// Exercise packed line storage with short strings containing mixed byte widths,
// separators, and zero bytes. One program keeps the native test overhead low.
func stringLinesCorpus() string {
	var source strings.Builder
	source.WriteString(`fn inspect(text: String) -> Nil {
    let lines = string_lines(text)
    println(len(lines))
    let mut index: Int = 0
    while index < len(lines) {
        println(hex_encode(string_to_bytes(lines[index])))
        index = index + 1
    }
}
`)
	alphabet := []string{"a", "é", "中", "👩", "\n", "\r", "\x00"}
	var add func(string, int)
	add = func(prefix string, remaining int) {
		fmt.Fprintf(&source, "inspect(%s)\n", strconv.Quote(prefix))
		if remaining > 0 {
			for _, value := range alphabet {
				add(prefix+value, remaining-1)
			}
		}
	}
	add("", 3)
	return source.String()
}

func TestDirectELFStringLinesCorpusMatchesInterpreter(t *testing.T) {
	assertDirectKIRMatchesInterpreter(t, stringLinesCorpus(), "string-lines-corpus")
}

func TestDirectPEStringLinesCorpusMatchesInterpreter(t *testing.T) {
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, stringLinesCorpus(), DefaultLimits())
	if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
		t.Fatalf("PE corpus differs, output lengths %d/%d, stderr length %d, status %d, error %v", len(nativeOut), len(out), len(nativeErr), status, diagnostic)
	}
}
