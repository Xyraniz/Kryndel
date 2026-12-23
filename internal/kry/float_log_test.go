package kry

import (
	"math"
	"testing"
)

func TestSubnormalLogarithms(t *testing.T) {
	for _, bits := range []uint64{1, 2, 3, 12345, 0x0008000000000000, 0x000fffffffffffff} {
		x := math.Float64frombits(bits)
		// Log2 normalizes its input through Frexp, providing an independent
		// reference for the magnitude of the natural logarithm.
		want := math.Log2(x) * math.Ln2
		got := logPositive(x)
		if math.Abs(got-want) > 2e-13 {
			t.Errorf("log(%g) = %.17g, want approximately %.17g", x, got, want)
		}
		for _, op := range []string{"log", "log10", "log2"} {
			value, diagnostic := (&Runtime{}).evalBuiltin(nil, Builtin{Name: op}, []Value{floatVal(x)})
			if diagnostic != nil {
				t.Fatalf("%s(%g): %v", op, x, diagnostic)
			}
			expected := got
			if op == "log10" {
				expected *= 1 / math.Ln10
			} else if op == "log2" {
				expected = math.Log2(x)
			}
			if value.F != expected {
				t.Errorf("%s(%g) = %.17g, want %.17g", op, x, value.F, expected)
			}
		}
	}
}
