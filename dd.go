package main

import "math"

// dd is a double-double floating-point number (hi + lo) providing ~106 bits
// (~31 decimal digits) of significand precision with zero heap allocations.
type dd struct {
	hi, lo float64
}

func ddFromFloat(x float64) dd {
	return dd{hi: x}
}

func (a dd) float64() float64 {
	return a.hi + a.lo
}

func (a dd) neg() dd {
	return dd{hi: -a.hi, lo: -a.lo}
}

func quickTwoSum(a, b float64) dd {
	s := a + b
	e := b - (s - a)
	return dd{hi: s, lo: e}
}

func twoSum(a, b float64) dd {
	s := a + b
	v := s - a
	e := (a - (s - v)) + (b - v)
	return dd{hi: s, lo: e}
}

func twoProd(a, b float64) dd {
	p := a * b
	e := math.FMA(a, b, -p)
	return dd{hi: p, lo: e}
}

func ddAdd(a, b dd) dd {
	s := twoSum(a.hi, b.hi)
	t := twoSum(a.lo, b.lo)
	s.lo += t.hi
	s = quickTwoSum(s.hi, s.lo)
	s.lo += t.lo
	return quickTwoSum(s.hi, s.lo)
}

func ddAddFloat(a dd, b float64) dd {
	s := twoSum(a.hi, b)
	s.lo += a.lo
	return quickTwoSum(s.hi, s.lo)
}

func ddSub(a, b dd) dd {
	return ddAdd(a, b.neg())
}

func ddMul(a, b dd) dd {
	p := twoProd(a.hi, b.hi)
	p.lo += a.hi*b.lo + a.lo*b.hi
	return quickTwoSum(p.hi, p.lo)
}

func ddSqr(a dd) dd {
	p := twoProd(a.hi, a.hi)
	p.lo += 2.0 * a.hi * a.lo
	return quickTwoSum(p.hi, p.lo)
}

func ddMul2(a dd) dd {
	return dd{hi: 2.0 * a.hi, lo: 2.0 * a.lo}
}

// inMainCardioidOrBulbStrict checks if (ca, cb) is strictly inside the main cardioid
// or period-2 bulb with a safety margin so float64 rounding never misclassifies a
// deep-zoom point on the exact boundary.
func inMainCardioidOrBulbStrict(ca, cb float64) bool {
	const margin = 1e-11
	cb2 := cb * cb
	x := ca - 0.25
	q := x*x + cb2
	if q*(q+x) < 0.25*cb2-margin {
		return true
	}
	x1 := ca + 1.0
	return x1*x1+cb2 < 0.0625-margin
}

// isConvergentDD evaluates Mandelbrot convergence in double-double precision (~106-bit).
func isConvergentDD(ca, cb dd) (bool, int) {
	if inMainCardioidOrBulbStrict(ca.hi, cb.hi) {
		return true, maxIter
	}
	var a, b dd
	var oldA, oldB dd
	period := 0
	checkEvery := 20
	for i := 0; i < maxIter; i++ {
		as := ddSqr(a)
		bs := ddSqr(b)
		if as.hi+bs.hi > 16.0 {
			return false, i
		}
		nextA := ddAdd(ddSub(as, bs), ca)
		nextB := ddAdd(ddMul2(ddMul(a, b)), cb)
		a, b = nextA, nextB

		da := ddSub(a, oldA)
		db := ddSub(b, oldB)
		if math.Abs(da.hi) < 1e-26 && math.Abs(db.hi) < 1e-26 {
			return true, maxIter
		}
		period++
		if period >= checkEvery {
			period = 0
			oldA, oldB = a, b
			checkEvery *= 2
		}
	}
	return true, maxIter
}

func evalMandelbrotDD(ca, cb dd, limit int) float32 {
	if inMainCardioidOrBulbStrict(ca.hi, cb.hi) {
		return smoothConverged
	}
	var a, b dd
	var oldA, oldB dd
	period := 0
	checkEvery := 20
	for i := 0; i < limit; i++ {
		as := ddSqr(a)
		bs := ddSqr(b)
		magSq := as.hi + bs.hi
		if magSq > bailoutSq {
			return smoothEscape(i, magSq)
		}
		nextA := ddAdd(ddSub(as, bs), ca)
		nextB := ddAdd(ddMul2(ddMul(a, b)), cb)
		a, b = nextA, nextB

		da := ddSub(a, oldA)
		db := ddSub(b, oldB)
		if math.Abs(da.hi) < 1e-26 && math.Abs(db.hi) < 1e-26 {
			return smoothConverged
		}
		period++
		if period >= checkEvery {
			period = 0
			oldA, oldB = a, b
			checkEvery *= 2
		}
	}
	return smoothConverged
}
