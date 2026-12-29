// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package fractal

import (
	"fmt"
	"math"
	"math/big"
)

// DD is a double-double floating-point number represented as the unevaluated sum
// Hi + Lo where |Lo| <= 0.5*ulp(Hi) (ulp: unit in the last place, the spacing
// between adjacent float64 values). It provides ~106 bits (~31 decimal digits)
// of significand precision with zero heap allocations using Dekker/Knuth
// error-free transformations and hardware FMA.
type DD struct {
	Hi, Lo float64
}

// DDFromFloat converts a standard float64 into a double-double value.
func DDFromFloat(x float64) DD {
	return DD{Hi: x}
}

// Float64 converts a double-double value back to a single float64.
func (a DD) Float64() float64 {
	return a.Hi + a.Lo
}

// Neg returns -a.
func (a DD) Neg() DD {
	return DD{Hi: -a.Hi, Lo: -a.Lo}
}

// quickTwoSum computes fl(a+b) and its exact rounding error assuming |a| >= |b|
// (Dekker's FastTwoSum algorithm).
func quickTwoSum(a, b float64) DD {
	s := a + b
	e := b - (s - a)
	return DD{Hi: s, Lo: e}
}

// twoSum computes fl(a+b) and its exact rounding error without ordering
// assumptions (Knuth's TwoSum algorithm).
func twoSum(a, b float64) DD {
	s := a + b
	v := s - a
	e := (a - (s - v)) + (b - v)
	return DD{Hi: s, Lo: e}
}

// twoProd computes fl(a*b) and its exact rounding error in two operations using
// a hardware fused multiply-add (FMA).
func twoProd(a, b float64) DD {
	p := a * b
	e := math.FMA(a, b, -p)
	return DD{Hi: p, Lo: e}
}

// DDAdd returns a + b in double-double precision.
func DDAdd(a, b DD) DD {
	s := twoSum(a.Hi, b.Hi)
	t := twoSum(a.Lo, b.Lo)
	s.Lo += t.Hi
	s = quickTwoSum(s.Hi, s.Lo)
	s.Lo += t.Lo
	return quickTwoSum(s.Hi, s.Lo)
}

// DDAddFloat returns a + b where b is a float64.
func DDAddFloat(a DD, b float64) DD {
	s := twoSum(a.Hi, b)
	s.Lo += a.Lo
	return quickTwoSum(s.Hi, s.Lo)
}

// DDSub returns a - b in double-double precision.
func DDSub(a, b DD) DD {
	return DDAdd(a, b.Neg())
}

// ddAddFast returns a + b using Hida-Li-Bailey "sloppy" double-double addition
// (one twoSum + one quickTwoSum, 10 FP ops instead of 20). It preserves ~105
// bits of precision (well above MinViewportSpan = 1e-28) and inlines cleanly
// inside EvalDEDD.
func ddAddFast(a, b DD) DD {
	s := twoSum(a.Hi, b.Hi)
	s.Lo += a.Lo + b.Lo
	return quickTwoSum(s.Hi, s.Lo)
}

// ddSubFast returns a - b using sloppy double-double subtraction.
func ddSubFast(a, b DD) DD {
	return ddAddFast(a, b.Neg())
}

// DDMul returns a * b in double-double precision.
func DDMul(a, b DD) DD {
	p := twoProd(a.Hi, b.Hi)
	p.Lo += a.Hi*b.Lo + a.Lo*b.Hi
	return quickTwoSum(p.Hi, p.Lo)
}

// DDSqr returns a * a in double-double precision.
func DDSqr(a DD) DD {
	p := twoProd(a.Hi, a.Hi)
	p.Lo += 2.0 * a.Hi * a.Lo
	return quickTwoSum(p.Hi, p.Lo)
}

// DDMul2 returns 2 * a in double-double precision. Because multiplying by 2
// only increments the binary exponent, it is exact with no rounding error.
func DDMul2(a DD) DD {
	return DD{Hi: 2.0 * a.Hi, Lo: 2.0 * a.Lo}
}

// ParseDD parses a base-10 floating-point string into a double-double value,
// preserving full ~31-digit precision. It rejects NaN, Inf, and malformed input.
func ParseDD(s string) (DD, error) {
	f, _, err := big.ParseFloat(s, 10, 128, big.ToNearestEven)
	if err != nil {
		return DD{}, err
	}
	if f.IsInf() {
		return DD{}, fmt.Errorf("value out of range: %q", s)
	}
	hi, _ := f.Float64()
	if math.IsNaN(hi) || math.IsInf(hi, 0) {
		return DD{}, fmt.Errorf("value out of range: %q", s)
	}
	var hiBig, rem big.Float
	hiBig.SetPrec(128).SetFloat64(hi)
	rem.SetPrec(128).Sub(f, &hiBig)
	lo, _ := rem.Float64()
	if math.IsNaN(lo) || math.IsInf(lo, 0) {
		lo = 0
	}
	return quickTwoSum(hi, lo), nil
}

// Format formats a with prec digits after the decimal point, preserving all
// ~31 significant digits of double-double precision.
func (a DD) Format(prec int) string {
	if math.IsNaN(a.Hi) || math.IsNaN(a.Lo) {
		return "NaN"
	}
	if math.IsInf(a.Hi, 0) || math.IsInf(a.Lo, 0) {
		sum := a.Hi + a.Lo
		if math.IsNaN(sum) {
			return "NaN"
		}
		if sum < 0 {
			return "-Inf"
		}
		return "+Inf"
	}
	var hi, lo, sum big.Float
	hi.SetPrec(128).SetFloat64(a.Hi)
	lo.SetPrec(128).SetFloat64(a.Lo)
	sum.SetPrec(128).Add(&hi, &lo)
	return sum.Text('f', prec)
}
