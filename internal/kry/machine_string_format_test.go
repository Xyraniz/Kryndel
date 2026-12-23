package kry

import (
	"fmt"
	"strings"
	"testing"
)

func stringFormatCorpus() string {
	var source strings.Builder
	source.WriteString(`fn inspect(template: String, args: Array[String]) -> Nil {
    println(hex_encode(string_to_bytes(string_format(template, args))))
}
`)
	templates := []string{"", "plain", "{}", "{}{}", "{{}}", "{{{}}}", "{}}", "}}{{", "{{}", "{x}", "é{}中{}", "a\x00{}b", "{} {{ }} {} {}"}
	parts := [][]string{{}, {""}, {"a"}, {"é中👩", "{}"}, {"a\x00b", "", "x"}}
	for _, template := range templates {
		for _, args := range parts {
			encoded := make([]string, len(args))
			for index, value := range args {
				encoded[index] = trimSourceString(value)
			}
			fmt.Fprintf(&source, "inspect(%s, [%s])\n", trimSourceString(template), strings.Join(encoded, ","))
		}
	}
	return source.String()
}

func TestDirectELFStringFormatMatchesInterpreter(t *testing.T) {
	assertDirectKIRMatchesInterpreter(t, stringFormatCorpus(), "string-format")
}

func TestDirectPEStringFormatMatchesInterpreter(t *testing.T) {
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, stringFormatCorpus(), DefaultLimits())
	if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
		t.Fatalf("PE formatting differs, output lengths %d/%d, stderr length %d, status %d, error %v", len(nativeOut), len(out), len(nativeErr), status, diagnostic)
	}
}
