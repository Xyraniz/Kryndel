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

func TestDirectFloatArctangents(t *testing.T) {
	if runtime.GOARCH != "amd64" || (runtime.GOOS != "linux" && runtime.GOOS != "windows") {
		t.Skip("requires Linux or Windows amd64")
	}
	literal := func(x float64) string {
		s := strconv.FormatFloat(x, 'f', -1, 64)
		if !strings.Contains(s, ".") {
			s += ".0"
		}
		return s
	}
	values := []float64{0, math.Copysign(0, -1), 0.01, -0.01, 0.66, -0.66, 0.67, 1, -1, 2.414213562373095, 3, -100, math.MaxFloat64, math.SmallestNonzeroFloat64}
	rng := rand.New(rand.NewSource(42))
	for i := 0; i < 100; i++ {
		values = append(values, (rng.Float64()-0.5)*20)
	}
	var source strings.Builder
	var cases []string
	for i, y := range values {
		expr := "atan(" + literal(y) + ")"
		fmt.Fprintf(&source, "println(%s == %s)\n", expr, literal(math.Atan(y)))
		cases = append(cases, expr)
		for _, x := range []float64{0, math.Copysign(0, -1), -1, 1, values[(i+3)%len(values)]} {
			expr = "atan2(" + literal(y) + ", " + literal(x) + ")"
			fmt.Fprintf(&source, "println(%s == %s)\n", expr, literal(math.Atan2(y, x)))
			cases = append(cases, expr)
		}
	}
	program, checker := testProgram(t, source.String())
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
	exe := filepath.Join(t.TempDir(), "atan-test")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if err := os.WriteFile(exe, image, 0755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, exe).CombinedOutput()
	if err != nil {
		t.Fatalf("native execution: %v %q", err, out)
	}
	lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(lines) != len(cases) {
		t.Fatalf("got %d results, want %d", len(lines), len(cases))
	}
	for i, line := range lines {
		if line != "true" {
			t.Errorf("%s differs from Go", cases[i])
		}
	}
}
