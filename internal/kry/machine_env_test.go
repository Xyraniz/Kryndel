package kry

import (
	"runtime"
	"testing"
)

func TestDirectELFEnvGetMatchesInterpreter(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("generated ELF execution requires Linux/amd64")
	}
	t.Setenv("KRY_TEST_ENV_UNICODE", "é中🙂")
	t.Setenv("KRY_TEST_ENV_EMPTY", "")
	t.Setenv("KRY_TEST_ENV_INVALID", string([]byte{0xff}))
	source := `fn lookup(name: String) -> String {
    return unwrap_or(env_get(name), "missing")
}
println(lookup("KRY_TEST_ENV_UNICODE"))
println(lookup("KRY_TEST_ENV_EMPTY"))
println(lookup("KRY_TEST_ENV_UNICODE=extra"))
println(lookup(""))
`
	assertDirectKIRMatchesInterpreter(t, source, "env-get")
	assertDirectKIRMatchesInterpreter(t, `println(is_some(env_get("bad\x00name")))`, "env-invalid-name")
	assertDirectKIRMatchesInterpreter(t, `println(is_some(env_get("KRY_TEST_ENV_INVALID")))`, "env-invalid-value")
}
