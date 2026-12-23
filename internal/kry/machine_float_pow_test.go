package kry

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
	"testing"
)

func TestDirectFloatPowers(t *testing.T) {
	type pair struct{ x, y float64 }
	values := []pair{{0, 0}, {0, 2}, {math.Copysign(0, -1), 3}, {1, 1e300}, {-1, 1e300},
		{-2, 3}, {-2, 4}, {-2, -3}, {2, -1074}, {2, -1075}, {2, 1023}, {4, 0.5}, {4, -0.5},
		{0.1, 100}, {1.1, 100}, {math.SmallestNonzeroFloat64, 0.5}, {math.MaxFloat64, 1}}
	values = append(values, pair{math.Nextafter(1, 2), 0x1p52}, pair{math.Nextafter(1, 0), 0x1p53})
	rng := rand.New(rand.NewSource(75))
	for i := 0; i < 200; i++ {
		values = append(values, pair{0.1 + 5*rng.Float64(), (rng.Float64() - 0.5) * 40})
	}
	var source strings.Builder
	for _, p := range values {
		want := math.Pow(p.x, p.y)
		if !isFinite(want) {
			t.Fatalf("invalid test case %v", p)
		}
		tolerance := math.Max(math.Abs(want)*5e-14, math.SmallestNonzeroFloat64)
		fmt.Fprintf(&source, "println(abs(pow(%s, %s) - %s) <= %s)\n", floatTestLiteral(p.x), floatTestLiteral(p.y), floatTestLiteral(want), floatTestLiteral(tolerance))
	}
	fmt.Fprintln(&source, "println(atan2(pow(-0.0, 3.0), -1.0) == -3.141592653589793)")
	out, err := runDirectFloatProgram(t, source.String())
	if err != nil {
		t.Fatalf("native execution: %v %q", err, out)
	}
	lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(lines) != len(values)+1 {
		t.Fatalf("got %d results, want %d", len(lines), len(values)+1)
	}
	for i, line := range lines {
		if line != "true" {
			if i == len(values) {
				t.Error("negative zero sign was lost")
			} else {
				t.Errorf("pow(%g, %g) differs from Go", values[i].x, values[i].y)
			}
		}
	}
	for _, expression := range []string{"pow(-2.0, 0.5)", "pow(0.0, -1.0)", "pow(2.0, 1024.0)"} {
		if out, err := runDirectFloatProgram(t, "println("+expression+" == 0.0)"); err == nil {
			t.Errorf("%s should fail, got %q", expression, out)
		}
	}
}

func TestDirectFloatIntegerPowersExact(t *testing.T) {
	rng := rand.New(rand.NewSource(76))
	var source strings.Builder
	var cases []string
	for i := 0; i < 150; i++ {
		x := 0.1 + rng.Float64()*4
		if i%2 == 0 {
			x = -x
		}
		y := float64(rng.Intn(81) - 40)
		want := math.Pow(x, y)
		expr := fmt.Sprintf("pow(%s, %s)", floatTestLiteral(x), floatTestLiteral(y))
		fmt.Fprintf(&source, "println(%s == %s)\n", expr, floatTestLiteral(want))
		cases = append(cases, expr)
	}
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

func TestSubnormalPowers(t *testing.T) {
	x := math.SmallestNonzeroFloat64
	want := math.Sqrt(math.Sqrt(x))
	got := powFinite(x, 0.25)
	if math.Abs(got-want) > want*2e-13 {
		t.Fatalf("pow(%g, 0.25) = %.17g, want approximately %.17g", x, got, want)
	}
	var source strings.Builder
	fmt.Fprintf(&source, "println(abs(pow(%s, 0.25) - %s) <= %s)\n", floatTestLiteral(x), floatTestLiteral(want), floatTestLiteral(want*2e-13))
	out, err := runDirectFloatProgram(t, source.String())
	if err != nil || strings.TrimSpace(string(out)) != "true" {
		t.Fatalf("native subnormal power: %q, %v", out, err)
	}
}
