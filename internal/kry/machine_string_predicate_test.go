package kry

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

func stringPredicatePrograms() []struct{ name, source string } {
	return []struct{ name, source string }{
		{"empty and boundaries", `let value: String = "abcabc"
println(contains(value, ""))
println(starts_with(value, ""))
println(ends_with(value, ""))
println(contains("", ""))
println(contains("", "a"))
println(starts_with("", "a"))
println(ends_with("", "a"))
println(contains(value, "abcabcx"))
println(starts_with(value, "abcabc"))
println(ends_with(value, "abcabc"))
println(contains(value, "cab"))
println(starts_with(value, "cab"))
println(ends_with(value, "cab"))`},
		{"unicode and nul", `let value: String = "café\x00👩‍💻中"
println(contains(value, "é\x00👩"))
println(contains(value, "👩‍💻"))
println(contains(value, "é"))
println(starts_with(value, "café"))
println(starts_with(value, "afé"))
println(ends_with(value, "💻中"))
println(ends_with(value, "中x"))`},
		{"evaluation order", `fn mark(value: String) -> String { println(value); return value }
println(contains(mark("abc"), mark("b")))
println(starts_with(mark("abc"), mark("a")))
println(ends_with(mark("abc"), mark("c")))
println(contains(mark("a") + mark("bc"), mark("b") + mark("c")))`},
	}
}

func TestDirectELFStringPredicatesMatchInterpreter(t *testing.T) {
	for _, test := range stringPredicatePrograms() {
		t.Run(test.name, func(t *testing.T) {
			assertDirectKIRMatchesInterpreter(t, test.source, "string-predicates")
		})
	}
}

func TestDirectPEStringPredicatesMatchInterpreter(t *testing.T) {
	for _, test := range stringPredicatePrograms() {
		t.Run(test.name, func(t *testing.T) {
			out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, test.source, DefaultLimits())
			wantStatus, wantErr := 0, ""
			if diagnostic != nil {
				wantStatus, wantErr = 1, "kryndel: "+diagnostic.Message+"\n"
			}
			if nativeOut != out || nativeErr != wantErr || status != wantStatus {
				t.Fatalf("PE output/stderr/status = %q/%q/%d, want %q/%q/%d", nativeOut, nativeErr, status, out, wantErr, wantStatus)
			}
		})
	}
}

func TestDirectStringPredicateCorpus(t *testing.T) {
	var source strings.Builder
	values := []string{"", "a", "aa", "aba", "abab", "b", "café", "é", "\x00x", "中"}
	for _, value := range values {
		for _, needle := range values {
			for _, operation := range []string{"contains", "starts_with", "ends_with"} {
				fmt.Fprintf(&source, "println(%s(%s, %s))\n", operation, strconv.Quote(value), strconv.Quote(needle))
			}
		}
	}
	t.Run("ELF", func(t *testing.T) {
		assertDirectKIRMatchesInterpreter(t, source.String(), "string-predicate-corpus")
	})
	t.Run("PE", func(t *testing.T) {
		out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, source.String(), DefaultLimits())
		if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
			t.Fatalf("PE corpus differs from interpreter, diagnostic=%v stderr=%q status=%d", diagnostic, nativeErr, status)
		}
	})
}
