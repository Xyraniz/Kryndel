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

func TestDirectFloatLogarithms(t *testing.T) {
	if runtime.GOARCH != "amd64" || (runtime.GOOS != "linux" && runtime.GOOS != "windows") {
		t.Skip("requires Linux or Windows amd64")
	}
	literal := func(value float64) string {
		s := strconv.FormatFloat(value, 'f', -1, 64)
		if !strings.Contains(s, ".") {
			s += ".0"
		}
		return s
	}
	var source strings.Builder
	values := []float64{0.001, 0.01, 0.1, 0.5, 0.7, 0.7071067811865476, 0.99, 1, 1.0000000000000002, 1.1, 1.5, 2, 3, 10, 100, 1e-12, 1e12}
	values = append(values, math.SmallestNonzeroFloat64, math.Float64frombits(0x000fffffffffffff), math.Float64frombits(0x0010000000000000), math.MaxFloat64)
	random := rand.New(rand.NewSource(17))
	for i := 0; i < 100; i++ {
		values = append(values, math.Ldexp(0.5+0.5*random.Float64(), random.Intn(1800)-900))
	}
	for _, value := range values {
		for _, op := range []struct {
			name string
			fn   func(float64) float64
		}{
			{"log", math.Log}, {"log10", math.Log10}, {"log2", math.Log2},
		} {
			want := op.fn(value)
			if value < 0x1p-1022 {
				switch op.name {
				case "log":
					want = logPositive(value)
				case "log10":
					want = logPositive(value) * (1 / math.Ln10)
				}
			}
			fmt.Fprintf(&source, "println(%s(%s) == %s)\n", op.name, literal(value), literal(want))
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
	exe := filepath.Join(t.TempDir(), "log-test")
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
	if len(lines) != len(values)*3 {
		t.Fatalf("got %d results: %q", len(lines), out)
	}
	for i, line := range lines {
		if line != "true" {
			t.Errorf("logarithm case %d differs from Go", i)
		}
	}
}

func TestDirectFloatLogDomain(t *testing.T) {
	if runtime.GOARCH != "amd64" || (runtime.GOOS != "linux" && runtime.GOOS != "windows") {
		t.Skip("requires Linux or Windows amd64")
	}
	for _, operation := range []string{"log", "log10", "log2"} {
		for _, value := range []string{"0.0", "-1.0"} {
			t.Run(operation+"/"+value, func(t *testing.T) {
				program, checker := testProgram(t, "println("+operation+"("+value+") == 0.0)")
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
				exe := filepath.Join(t.TempDir(), "domain-test")
				if runtime.GOOS == "windows" {
					exe += ".exe"
				}
				if err := os.WriteFile(exe, image, 0755); err != nil {
					t.Fatal(err)
				}
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				defer cancel()
				out, err := exec.CommandContext(ctx, exe).CombinedOutput()
				if err == nil || ctx.Err() != nil {
					t.Fatalf("expected a domain failure, got %q, %v", out, err)
				}
			})
		}
	}
}
