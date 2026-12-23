package kry

import (
	"runtime"
	"testing"
)

func TestDirectPEEnvGetMatchesInterpreter(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("generated PE execution requires Windows/amd64")
	}
	t.Setenv("KRY_TEST_ENV_UNICODE", "é中🙂")
	t.Setenv("KRY_TEST_ENV_EMPTY", "")
	cases := []struct{ name, source string }{
		{"lookup", `fn lookup(name: String) -> String {
    return unwrap_or(env_get(name), "missing")
}
println(lookup("KRY_TEST_ENV_UNICODE"))
println(lookup("kry_test_env_unicode"))
println(lookup("KRY_TEST_ENV_EMPTY"))
println(lookup("KRY_TEST_ENV_UNICODE=extra"))
println(lookup(""))
let mut i: Int = 0
while i < 100 {
    if lookup("KRY_TEST_ENV_UNICODE") != "é中🙂" { println("wrong") }
    i = i + 1
}
`},
		{"nul", `println(is_some(env_get("bad\x00name")))`},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, test.source, DefaultLimits())
			if diagnostic == nil {
				if status != 0 || nativeErr != "" || nativeOut != out {
					t.Fatalf("interpreter=%q native=%q stderr=%q status=%d", out, nativeOut, nativeErr, status)
				}
			} else if status != 1 || nativeOut != out || nativeErr != "kryndel: environment name cannot contain NUL\n" {
				t.Fatalf("diagnostic=%v native=%q stderr=%q status=%d", diagnostic, nativeOut, nativeErr, status)
			}
		})
	}
}
