package kry

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
	"testing"
)

func TestDirectFloatTrigonometry(t *testing.T) {
	values := []float64{0, math.Copysign(0, -1), 0.01, -0.01, math.Pi / 4, math.Pi / 2, math.Pi, -math.Pi, 2 * math.Pi,
		0x1p29 - 1, 0x1p29, 0x1p29 + 1, 1e30, -1e100, 1e300, math.MaxFloat64, math.SmallestNonzeroFloat64}
	rng := rand.New(rand.NewSource(61))
	for i := 0; i < 100; i++ {
		values = append(values, (rng.Float64()-0.5)*1e5)
		values = append(values, math.Ldexp(0.5+rng.Float64()/2, 30+rng.Intn(990)))
	}
	var source strings.Builder
	var cases []string
	for _, x := range values {
		for _, op := range []struct {
			name string
			fn   func(float64) float64
		}{{"sin", math.Sin}, {"cos", math.Cos}, {"tan", math.Tan}} {
			expr := op.name + "(" + floatTestLiteral(x) + ")"
			fmt.Fprintf(&source, "println(%s == %s)\n", expr, floatTestLiteral(op.fn(x)))
			cases = append(cases, fmt.Sprintf("%s(%g)", op.name, x))
		}
	}
	fmt.Fprintln(&source, "println(atan2(sin(-0.0), -1.0) == -3.141592653589793)")
	fmt.Fprintln(&source, "println(atan2(tan(-0.0), -1.0) == -3.141592653589793)")
	cases = append(cases, "sin negative zero", "tan negative zero")
	out, err := runDirectFloatProgram(t, source.String())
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
