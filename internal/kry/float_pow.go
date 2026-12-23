package kry

import "math"

// powFinite normalizes subnormal bases before taking their logarithm.
// The multiplication and exponent tracking follow Go's math/pow algorithm.
func powFinite(x, y float64) float64 {
	if x <= 0 || x >= 0x1p-1022 || !isFinite(y) || y == 0.5 || y == -0.5 {
		return math.Pow(x, y)
	}
	integer, fraction := math.Modf(math.Abs(y))
	if fraction == 0 {
		return math.Pow(x, y)
	}
	if integer >= 0x1p63 {
		if y > 0 {
			return 0
		}
		return math.Inf(1)
	}
	if fraction > 0.5 {
		fraction--
		integer++
	}
	answer := expFinite(fraction * logPositive(x))
	base, exponent := math.Frexp(x)
	answerExponent := 0
	for i := int64(integer); i != 0; i >>= 1 {
		if exponent < -4096 || exponent > 4096 {
			answerExponent += exponent
			break
		}
		if i&1 != 0 {
			answer *= base
			answerExponent += exponent
		}
		base *= base
		exponent *= 2
		if base < 0.5 {
			base *= 2
			exponent--
		}
	}
	if y < 0 {
		answer = 1 / answer
		answerExponent = -answerExponent
	}
	return math.Ldexp(answer, answerExponent)
}
