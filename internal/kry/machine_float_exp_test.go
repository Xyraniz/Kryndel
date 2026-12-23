package kry

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func runDirectFloatProgram(t *testing.T, source string) ([]byte, error) {
	t.Helper()
	if runtime.GOARCH != "amd64" || (runtime.GOOS != "linux" && runtime.GOOS != "windows") {
		t.Skip("requires Linux or Windows amd64")
	}
	program, checker := testProgram(t, source)
	target := NativeTarget{OS: runtime.GOOS, Arch: runtime.GOARCH}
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
	exe := filepath.Join(t.TempDir(), "float-test")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if err := os.WriteFile(exe, image, 0755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, exe).CombinedOutput()
	if ctx.Err() != nil {
		t.Fatal(ctx.Err())
	}
	return out, err
}

func floatTestLiteral(x float64) string {
	s := strconv.FormatFloat(x, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

func TestDirectFloatExponential(t *testing.T) {
	values := []float64{-1000, -746, -745.2, -745, -744, -710, -709, -1, -0.01, 0, 0.01, 1, 10, 709, 709.45, 709.78}
	rng := rand.New(rand.NewSource(19))
	for i := 0; i < 150; i++ {
		values = append(values, rng.Float64()*1450-740)
	}
	var source strings.Builder
	for _, x := range values {
		want := math.Exp(x)
		if math.IsInf(want, 1) && x <= 7.09782712893383973096e+02 {
			half := math.Exp(x / 2)
			want = half * half
		}
		ulp := want - math.Nextafter(want, 0)
		if want == 0 {
			ulp = math.SmallestNonzeroFloat64
		}
		fmt.Fprintf(&source, "println(abs(exp(%s) - %s) <= %s)\n", floatTestLiteral(x), floatTestLiteral(want), floatTestLiteral(4*ulp))
	}
	for _, line := range strings.Split(strings.TrimSuffix(source.String(), "\n"), "\n") {
		if _, diagnostic := Parse(&Source{Name: "exp-test", Text: line}, DefaultLimits()); diagnostic != nil {
			t.Fatalf("invalid generated expression %q: %s", line, diagnostic.Message)
		}
	}
	fmt.Fprintf(&source, "println(exp(-745.0) == %s)\n", floatTestLiteral(math.SmallestNonzeroFloat64))
	fmt.Fprintln(&source, "println(exp(-746.0) == 0.0)")
	values = append(values, -745, -746)
	out, err := runDirectFloatProgram(t, source.String())
	if err != nil {
		t.Fatalf("native execution: %v %q", err, out)
	}
	lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(lines) != len(values) {
		t.Fatalf("got %d results, want %d", len(lines), len(values))
	}
	for i, line := range lines {
		if line != "true" {
			t.Errorf("exp(%g) differs by more than 4 ulps", values[i])
		}
	}
	if out, err := runDirectFloatProgram(t, "println(exp(710.0) == 0.0)"); err == nil {
		t.Fatalf("expected overflow failure, got %q", out)
	}
}

func TestExponentialUpperBoundary(t *testing.T) {
	for _, x := range []float64{709.4, 709.45, 709.78, 7.09782712893383973096e+02} {
		value, diagnostic := (&Runtime{}).evalBuiltin(nil, Builtin{Name: "exp"}, []Value{floatVal(x)})
		if diagnostic != nil || !isFinite(value.F) || value.F <= 0 {
			t.Errorf("exp(%g) = %g, diagnostic %v", x, value.F, diagnostic)
		}
	}
}
