package kry

import (
	"runtime"
	"testing"
)

const nativeYieldSource = `fn run() -> Int {
    let mut i = 0
    while i < 5 {
        yield_now()
        i = i + 1
    }
    return i
}
yield_now()
println(run())
`

func TestDirectELFYieldNowMatchesInterpreter(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("generated ELF execution requires Linux/amd64")
	}
	assertDirectKIRMatchesInterpreter(t, nativeYieldSource, "yield-now")
}

func TestDirectPEYieldNowMatchesInterpreter(t *testing.T) {
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, nativeYieldSource, DefaultLimits())
	if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
		t.Fatalf("PE output/stderr/status = %q/%q/%d, want %q with no error (%v)", nativeOut, nativeErr, status, out, diagnostic)
	}
}
