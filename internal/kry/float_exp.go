package kry

import "math"

// expFinite avoids an intermediate overflow when the final result still fits
// in binary64. Some amd64 implementations scale by 2^1024 directly.
func expFinite(x float64) float64 {
	if x >= 709.4 && x <= 7.09782712893383973096e+02 {
		half := math.Exp(x / 2)
		return half * half
	}
	return math.Exp(x)
}
