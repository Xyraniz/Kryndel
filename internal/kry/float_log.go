package kry

import "math"

// logPositive normalizes subnormal inputs before evaluating the logarithm.
// The polynomial follows Go's math/log implementation. Its license and the
// original Sun notice are preserved in scripts/native/NOTICE-float-log.txt.
func logPositive(x float64) float64 {
	if x >= 0x1p-1022 || x <= 0 || math.IsNaN(x) {
		return math.Log(x)
	}
	const (
		ln2Hi = 6.93147180369123816490e-01
		ln2Lo = 1.90821492927058770002e-10
		l1    = 6.666666666666735130e-01
		l2    = 3.999999999940941908e-01
		l3    = 2.857142874366239149e-01
		l4    = 2.222219843214978396e-01
		l5    = 1.818357216161805012e-01
		l6    = 1.531383769920937332e-01
		l7    = 1.479819860511658591e-01
	)
	fraction, exponent := math.Frexp(x)
	if fraction < math.Sqrt2/2 {
		fraction *= 2
		exponent--
	}
	f := fraction - 1
	s := f / (2 + f)
	s2 := s * s
	s4 := s2 * s2
	t1 := s2 * (l1 + s4*(l3+s4*(l5+s4*l7)))
	t2 := s4 * (l2 + s4*(l4+s4*l6))
	halfSquare := 0.5 * f * f
	k := float64(exponent)
	return k*ln2Hi - ((halfSquare - (s*(halfSquare+(t1+t2)) + k*ln2Lo)) - f)
}
