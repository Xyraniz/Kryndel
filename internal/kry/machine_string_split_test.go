package kry

import (
	"fmt"
	"strings"
	"testing"
)

func stringSplitCorpus() string {
	var source strings.Builder
	source.WriteString(`fn inspect(text: String, separator: String) -> Nil {
    let parts = split(text, separator)
    println(len(parts))
    let mut index: Int = 0
    while index < len(parts) {
        println(hex_encode(string_to_bytes(parts[index])))
        index = index + 1
    }
}
`)
	values := []string{"", "a", "aa", "aaa", "ababa", "banana", "::a::::", "é中👩", "a\x00b\x00", "\n\r\n"}
	alphabet := []string{"a", "é", "\n", "\x00"}
	for _, first := range alphabet {
		for _, second := range alphabet {
			for _, third := range alphabet {
				values = append(values, first+second+third)
			}
		}
	}
	for _, value := range values {
		for _, separator := range []string{"", "a", "aa", "ab", "::", "é", "中", "\x00", "\n"} {
			fmt.Fprintf(&source, "inspect(%s, %s)\n", trimSourceString(value), trimSourceString(separator))
		}
	}
	return source.String()
}

func TestDirectELFStringSplitMatchesInterpreter(t *testing.T) {
	assertDirectKIRMatchesInterpreter(t, stringSplitCorpus(), "string-split")
}

func TestDirectPEStringSplitMatchesInterpreter(t *testing.T) {
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, stringSplitCorpus(), DefaultLimits())
	if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
		t.Fatalf("PE split differs, output lengths %d/%d, stderr length %d, status %d, error %v", len(nativeOut), len(out), len(nativeErr), status, diagnostic)
	}
}

func TestDirectPEStringSplitSmall(t *testing.T) {
	for _, test := range []struct{ value, separator string }{
		{"", ""}, {"", "a"}, {"a", ""}, {"a", "a"}, {"a", "aa"}, {"aa", "a"}, {"ababa", "ab"}, {"é中👩", ""},
	} {
		t.Run(fmt.Sprintf("%q/%q", test.value, test.separator), func(t *testing.T) {
			source := fmt.Sprintf("let parts = split(%s, %s)\nprintln(len(parts))\nprintln(array_join(parts, \"|\"))", trimSourceString(test.value), trimSourceString(test.separator))
			out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, source, DefaultLimits())
			if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
				t.Fatalf("PE split = %q/%q/%d, want %q (%v)", nativeOut, nativeErr, status, out, diagnostic)
			}
		})
	}
}
