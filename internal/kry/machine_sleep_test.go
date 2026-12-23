package kry

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const nativeSleepSource = `fn run() -> Int {
    let mut n = 0
    if is_ok(sleep_ms(0)) { n = n + 1 }
    if is_ok(sleep_ms(23)) { n = n + 2 }
    match sleep_ms(0) {
        ok(_) => { n = n + 4 }
        err(message) => { n = n + len(message) }
    }
    return n
}
println(run())
`

func TestDirectELFSleepMSMatchesInterpreter(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("generated ELF execution requires Linux/amd64")
	}
	assertDirectKIRMatchesInterpreter(t, nativeSleepSource, "sleep-ms")
}

func TestDirectPESleepMSMatchesInterpreter(t *testing.T) {
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, nativeSleepSource, DefaultLimits())
	if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
		t.Fatalf("PE output/stderr/status = %q/%q/%d, want %q with no error (%v)", nativeOut, nativeErr, status, out, diagnostic)
	}
}

func TestDirectSleepMSDeadlineAndNegative(t *testing.T) {
	if runtime.GOARCH != "amd64" || (runtime.GOOS != "linux" && runtime.GOOS != "windows") {
		t.Skip("native sleep execution requires Linux or Windows amd64")
	}
	for _, tc := range []struct {
		name, source, message string
	}{
		{"deadline", "sleep_ms(5000)\nprintln(\"after\")\n", "wall-clock execution limit exceeded"},
		{"negative", "sleep_ms(-1)\nprintln(\"after\")\n", "sleep duration cannot be negative"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			program, checker := testProgram(t, tc.source)
			limits := DefaultLimits()
			limits.MaxWallTimeMS = 100
			checker.Lim, checker.Env.Lim = limits, limits
			target := NativeTarget{OS: runtime.GOOS, Arch: "amd64"}
			var image []byte
			var err error
			if runtime.GOOS == "windows" {
				image, err = BuildDirectPE(program, checker, target)
			} else {
				image, err = BuildDirectELF(program, checker, target)
			}
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "sleep-test")
			if runtime.GOOS == "windows" {
				path += ".exe"
			}
			if err := os.WriteFile(path, image, 0o700); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			out, err := exec.CommandContext(ctx, path).CombinedOutput()
			if ctx.Err() != nil || err == nil || !strings.Contains(string(out), tc.message) || strings.Contains(string(out), "after") {
				t.Fatalf("native result = %q, %v, context %v", out, err, ctx.Err())
			}
		})
	}
}
