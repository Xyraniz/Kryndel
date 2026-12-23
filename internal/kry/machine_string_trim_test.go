package kry

import (
	"fmt"
	"strings"
	"testing"
	"unicode"
)

func trimSourceString(value string) string {
	escape := strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "\n", "\\n", "\r", "\\r", "\t", "\\t", "\v", "\\x0b", "\f", "\\x0c", "\x00", "\\x00")
	return "\"" + escape.Replace(value) + "\""
}

func stringTrimCorpus() string {
	var source strings.Builder
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if !unicode.IsSpace(r) {
			continue
		}
		space := string(r)
		for _, value := range []string{space, space + "é" + space, "a" + space + "b"} {
			fmt.Fprintf(&source, "println(\"[\" + trim(%s) + \"]\")\n", trimSourceString(value))
		}
	}
	for _, value := range []string{"", "abc", "\x00", "\u0084", "\u00a1", "\u1681", "\u200b", "\u2027", "\u2030", "\u3001", "👩"} {
		fmt.Fprintf(&source, "println(\"[\" + trim(%s) + \"]\")\n", trimSourceString(" \t"+value+"\u00a0"))
	}
	return source.String()
}

func TestDirectELFStringTrimMatchesInterpreter(t *testing.T) {
	assertDirectKIRMatchesInterpreter(t, stringTrimCorpus(), "string-trim")
}

func TestDirectPEStringTrimMatchesInterpreter(t *testing.T) {
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, stringTrimCorpus(), DefaultLimits())
	if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
		t.Fatalf("PE trim differs, output lengths %d/%d, stderr length %d, status %d, error %v", len(nativeOut), len(out), len(nativeErr), status, diagnostic)
	}
}
