package kry

import (
	"fmt"
	"strings"
	"testing"
	"unicode"
)

func stringCaseCorpus() string {
	var source, chunk strings.Builder
	flush := func() {
		if chunk.Len() == 0 {
			return
		}
		for _, operation := range []string{"string_to_upper", "string_to_lower"} {
			fmt.Fprintf(&source, "println(hex_encode(string_to_bytes(%s(%s))))\n", operation, trimSourceString(chunk.String()))
		}
		chunk.Reset()
	}
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if unicode.ToUpper(r) == r && unicode.ToLower(r) == r {
			continue
		}
		chunk.WriteRune(r)
		if chunk.Len() >= 128 {
			flush()
		}
	}
	flush()
	for _, value := range []string{"", "aZ09\x00éßİıKſ", "中文👩", "𐐀𐐨", "ȿⱾ"} {
		for _, operation := range []string{"string_to_upper", "string_to_lower"} {
			fmt.Fprintf(&source, "println(hex_encode(string_to_bytes(%s(%s))))\n", operation, trimSourceString(value))
		}
	}
	return source.String()
}

func TestDirectELFStringCaseMatchesInterpreter(t *testing.T) {
	assertDirectKIRMatchesInterpreter(t, stringCaseCorpus(), "string-case")
}

func TestDirectPEStringCaseMatchesInterpreter(t *testing.T) {
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, stringCaseCorpus(), DefaultLimits())
	if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
		t.Fatalf("PE Unicode case differs, output lengths %d/%d, stderr length %d, status %d, error %v", len(nativeOut), len(out), len(nativeErr), status, diagnostic)
	}
}
