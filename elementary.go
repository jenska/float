package float

import (
	"math"
	"math/big"
	"math/bits"
)

// Pow, Atan2, Hypot, Cbrt, Asinh and Acosh.
//
// Like the other elementary functions they handle special operands exactly,
// evaluate the result in the 128-bit wide format and round it once.  Pow,
// Hypot and Cbrt can have results that are exactly representable, such as
// Pow(2, 10), Hypot(3, 4) or Cbrt(27); these are found with an exact
// comparison and returned without the inexact exception (see roundExact).

// roundExact rounds p, an approximation with a relative error below 2^-104
// of a value f, like p.round(e), but in a way that is also correct when f is
// exactly representable or exactly halfway between two representable values
// at the current rounding precision.  When p lies within 2^-100 of such a
// boundary value c, side(c) gives the sign of |f| - c from an exact
// computation, and f is rounded as c, or as c plus or minus a tiny amount.
// If side cannot decide, it reports false and p is rounded as it is.
func (e *Env) roundExact(p wide, side func(c wide) (int, bool)) X80 {
	if p.hi == 0 {
		return p.round(e)
	}
	// n significand bits at the rounding precision, fewer for subnormals
	n := 64
	switch e.RoundingPrecision {
	case 64:
		n = 53
	case 32:
		n = 24
	}
	const minExp = 1 - 0x3FFF // exponent of the smallest normal value
	if p.exp < minExp {
		n -= minExp - p.exp
	}
	if n < 1 {
		return p.round(e)
	}

	// The boundaries are the multiples of half an ulp: values with n+1
	// significant bits.  c is the one nearest to p, and dist how far p is.
	drop := uint(127 - n) // bits of hi:lo below the boundary grid, 63..126
	remHi, remLo := uint64(0), p.lo
	if drop >= 64 {
		remHi = p.hi & (1<<(drop-64) - 1)
	} else {
		remLo &= 1<<drop - 1
	}
	cHi, cLo := sub128(p.hi, p.lo, remHi, remLo)
	cExp := p.exp
	distHi, distLo := remHi, remLo
	halfHi, halfLo := uint64(0), uint64(1)<<((drop-1)&63)
	if drop-1 >= 64 {
		halfHi, halfLo = 1<<(drop-65), 0
	}
	if !lt128(remHi, remLo, halfHi, halfLo) { // the next boundary up is nearer
		unitHi, unitLo := uint64(0), uint64(1)<<(drop&63)
		if drop >= 64 {
			unitHi, unitLo = 1<<(drop-64), 0
		}
		distHi, distLo = sub128(unitHi, unitLo, remHi, remLo)
		var carry uint64
		cLo, carry = bits.Add64(cLo, unitLo, 0)
		cHi, carry = bits.Add64(cHi, unitHi, carry)
		if carry != 0 {
			cHi, cLo, cExp = 1<<63, 0, cExp+1
		}
	}
	if distHi != 0 || distLo >= 1<<27 { // 2^27 is 2^-100 of the leading bit
		return p.round(e)
	}
	s, ok := side(wide{false, cExp, cHi, cLo})
	if !ok {
		return p.round(e)
	}
	zExp := max(min(cExp+0x3FFF, 0x10000), -0x7000)
	switch {
	case s == 0:
		return e.roundAndPackFloatX80(e.RoundingPrecision, p.neg, zExp, cHi, cLo)
	case s > 0: // c followed by a sticky bit
		return e.roundAndPackFloatX80(e.RoundingPrecision, p.neg, zExp, cHi, cLo|1)
	}
	hi, lo := sub128(cHi, cLo, 0, 1) // just below c
	return e.normalizeRoundAndPackFloatX80(e.RoundingPrecision, p.neg, zExp, hi, lo)
}

// scaledInt returns the odd integer m and the exponent k with |a| = m * 2^k
// for the finite nonzero canonical a.
func scaledInt(a X80) (*big.Int, int) {
	exp := a.exp()
	if exp == 0 {
		exp = 1
	}
	tz := bits.TrailingZeros64(a.frac())
	return new(big.Int).SetUint64(a.frac() >> tz), exp - 0x3FFF - 63 + tz
}

// scaledIntWide is scaledInt for a nonzero wide value.
func scaledIntWide(c wide) (*big.Int, int) {
	m := uint128ToBig(c.hi, c.lo)
	tz := m.TrailingZeroBits()
	return m.Rsh(m, tz), c.exp - 127 + int(tz)
}

// cmpScaled returns the sign of a*2^ea - b*2^eb for a, b >= 0.
func cmpScaled(a *big.Int, ea int, b *big.Int, eb int) int {
	switch {
	case a.Sign() == 0 || b.Sign() == 0:
		return a.Sign() - b.Sign()
	case a.BitLen()+ea != b.BitLen()+eb:
		return cmpInt(a.BitLen()+ea, b.BitLen()+eb)
	case ea > eb: // the shift is below the bit lengths
		return new(big.Int).Lsh(a, uint(ea-eb)).Cmp(b)
	}
	return a.Cmp(new(big.Int).Lsh(b, uint(eb-ea)))
}

// ---- Pow ----

// isOddInteger reports whether the finite canonical a is an odd integer.
func isOddInteger(a X80) bool {
	aExp := a.exp()
	if aExp < 0x3FFF || aExp > 0x403E {
		return false
	}
	shift := 0x403E - aExp
	return a.frac()>>shift&1 != 0 && a.frac()<<(63-shift)<<1 == 0
}

// Pow returns a**b, the base `a' raised to the power `b', with the special
// cases of IEEE 754 and C99:
//
//	Pow(a, ±0) = 1 for any a, even a quiet NaN
//	Pow(1, b) = 1 for any b, even a quiet NaN
//	Pow(a, b) = NaN if a or b is a NaN otherwise, or a signaling NaN
//	Pow(±0, b) = ±Inf for b an odd integer < 0, with the divide-by-zero exception
//	Pow(±0, b) = +Inf for finite b < 0 and not an odd integer, with the divide-by-zero exception
//	Pow(±0, -Inf) = +Inf
//	Pow(±0, b) = ±0 for b an odd integer > 0
//	Pow(±0, b) = +0 for finite b > 0 and not an odd integer, and for b = +Inf
//	Pow(-1, ±Inf) = 1
//	Pow(a, +Inf) = +Inf for |a| > 1, and +0 for |a| < 1
//	Pow(a, -Inf) = +0 for |a| > 1, and +Inf for |a| < 1
//	Pow(+Inf, b) = +Inf for b > 0, and +0 for b < 0
//	Pow(-Inf, b) = Pow(-0, -b)
//	Pow(a, b) = NaN for finite a < 0 and finite b that is not an integer, with the invalid exception
//
// Results that are exactly representable, such as Pow(2, 10) or Pow(9, 0.5),
// are exact and raise no exception.
func (e *Env) Pow(a, b X80) X80 {
	a, b = a.canonical(), b.canonical()
	aNaN := a.exp() == 0x7FFF && a.frac()<<1 != 0
	bNaN := b.exp() == 0x7FFF && b.frac()<<1 != 0
	aZero, bZero := a.exp() == 0 && a.frac() == 0, b.exp() == 0 && b.frac() == 0
	aInf, bInf := a.exp() == 0x7FFF && !aNaN, b.exp() == 0x7FFF && !bNaN
	one := packFloatX80(false, 0x3FFF, 1<<63)
	switch {
	case a.IsSignalingNaN() || b.IsSignalingNaN():
		return e.propagateFloatX80NaN(a, b)
	case bZero || a == one: // even for a quiet NaN
		return one
	case aNaN || bNaN:
		return e.propagateFloatX80NaN(a, b)
	case aInf:
		// Pow(±Inf, b) = Pow(±0, -b)
		bOdd := !bInf && isOddInteger(b)
		if b.sign() {
			return packFloatX80(a.sign() && bOdd, 0, 0)
		}
		return packFloatX80(a.sign() && bOdd, 0x7FFF, 1<<63)
	case aZero:
		bOdd := !bInf && isOddInteger(b)
		if !b.sign() {
			return packFloatX80(a.sign() && bOdd, 0, 0)
		}
		if !bInf {
			e.Raise(ExceptionDivbyzero)
		}
		return packFloatX80(a.sign() && bOdd, 0x7FFF, 1<<63)
	case bInf:
		switch {
		case isAbsOne(a):
			return one
		case absGtOne(a) != b.sign():
			return packFloatX80(false, 0x7FFF, 1<<63)
		}
		return packFloatX80(false, 0, 0)
	}

	// finite nonzero a and b; the sign of the result
	neg := false
	if a.sign() {
		if !isInteger(b) {
			e.Raise(ExceptionInvalid)
			return e.defaultNaN()
		}
		neg = isOddInteger(b)
		a = a.Abs()
	}
	if a == one {
		return packFloatX80(neg, 0x3FFF, 1<<63)
	}

	// powers of two: 2^k raised to b is 2^(k*b), exact if k*b is an integer
	if x := wideFromX80(a); x.hi == 1<<63 && x.lo == 0 {
		if n, ok := powTwoExponent(x.exp, b); ok {
			return e.Scale(packFloatX80(neg, 0x3FFF, 1<<63), n)
		}
	}

	// |a|^b = e^(b ln|a|); beyond |t| = 2^14 the result over- or underflows
	t := wideFromX80(b).mul(lnW(wideFromX80(a)))
	if t.exp >= 14 {
		z := wOne.scale(0x10000)
		if t.neg {
			z = wOne.scale(-0x10000)
		}
		z.neg = neg
		return z.round(e)
	}
	z := expW(t)
	z.neg = neg
	return e.roundExact(z, func(c wide) (int, bool) { return powSide(a, b, c) })
}

// powTwoExponent returns k*b for the integer k and the finite nonzero b, if
// it is an integer; it is clamped to a range that over- or underflows.
func powTwoExponent(k int, b X80) (int, bool) {
	if isInteger(b) {
		if b.exp() > 0x3FFF+40 { // |k*b| > 2^40
			n := 1 << 40
			if (k < 0) != b.sign() {
				n = -n
			}
			return n, true
		}
		n := int(b.frac() >> (0x403E - b.exp()))
		if b.sign() {
			n = -n
		}
		return k * n, true
	}
	// b = m/2^j with odd m: k*b is an integer if 2^j divides k
	m, j := scaledInt(b)
	if j < -30 || !m.IsInt64() || m.Int64() > 1<<30 || k%(1<<-j) != 0 {
		return 0, false
	}
	n := int(m.Int64()) * (k >> -j)
	if b.sign() {
		n = -n
	}
	return n, true
}

// powSide returns the sign of a^b - c for finite a > 0, finite nonzero b and
// c > 0, from exact integer arithmetic.  It decides only if b = m/2^j with
// |m| <= 4096 and j <= 10: a^b is a rounding boundary only for such b, since
// an exact power with an odd base and a larger m has too many bits, and other
// b give irrational results.  The bound keeps the integers below a few
// hundred thousand bits.
func powSide(a, b X80, c wide) (int, bool) {
	mb, jb := scaledInt(b) // |b| = mb * 2^jb
	var m uint64           // |b| = m / 2^j
	j := 0
	if jb >= 0 {
		if !mb.IsUint64() || jb > 12 || mb.Uint64()<<jb > 4096 {
			return 0, false
		}
		m = mb.Uint64() << jb
	} else {
		if jb < -10 || !mb.IsUint64() || mb.Uint64() > 4096 {
			return 0, false
		}
		m, j = mb.Uint64(), -jb
	}
	ma, ea := scaledInt(a)
	mc, ec := scaledIntWide(c)
	// a^b > c  <=>  a^m > c^(2^j)          for b > 0
	//          <=>  a^m * c^(2^j) < 1      for b < 0
	pa := new(big.Int).Exp(ma, new(big.Int).SetUint64(m), nil)
	pc := new(big.Int).Exp(mc, big.NewInt(1<<j), nil)
	epa, epc := ea*int(m), ec<<j
	if !b.sign() {
		return cmpScaled(pa, epa, pc, epc), true
	}
	return -cmpScaled(pa.Mul(pa, pc), epa+epc, big.NewInt(1), 0), true
}

// ---- Hypot and Cbrt ----

// Hypot returns sqrt(a*a + b*b), without undue overflow or underflow.
// Hypot(±Inf, b) and Hypot(a, ±Inf) are +Inf even if the other operand is a
// quiet NaN; otherwise a NaN operand gives a NaN.  Exact results such as
// Hypot(3, 4) = 5 raise no exception.
func (e *Env) Hypot(a, b X80) X80 {
	a, b = a.canonical().Abs(), b.canonical().Abs()
	switch {
	case a.IsSignalingNaN() || b.IsSignalingNaN():
		return e.propagateFloatX80NaN(a, b)
	case a.IsInf() || b.IsInf():
		return packFloatX80(false, 0x7FFF, 1<<63)
	case a.IsNaN() || b.IsNaN():
		return e.propagateFloatX80NaN(a, b)
	case a.frac() == 0:
		return e.RoundToPrecision(b, e.RoundingPrecision)
	case b.frac() == 0:
		return e.RoundToPrecision(a, e.RoundingPrecision)
	}
	x, y := wideFromX80(a), wideFromX80(b)
	if x.exp < y.exp {
		a, b, x, y = b, a, y, x
	}
	if x.exp-y.exp >= 40 {
		// sqrt(a^2 + b^2) = a(1 + d) with 0 < d < b^2/(2a^2) < 2^-79, far
		// below the last bit of a: a followed by a sticky bit
		return e.nudge(a, true)
	}
	z := x.mul(x).add(y.mul(y)).sqrt() // the squares are exact
	return e.roundExact(z, func(c wide) (int, bool) {
		// a^2 + b^2 - c^2, with the squares aligned to the smaller exponent
		ma, ea := scaledInt(a)
		mb, eb := scaledInt(b)
		mc, ec := scaledIntWide(c)
		ma.Mul(ma, ma)
		mb.Mul(mb, mb)
		ea, eb = 2*ea, 2*eb
		if ea < eb {
			ma, mb, ea, eb = mb, ma, eb, ea
		}
		sum := ma.Lsh(ma, uint(ea-eb)).Add(ma, mb)
		return cmpScaled(sum, eb, mc.Mul(mc, mc), 2*ec), true
	})
}

// Cbrt returns the cube root of `a'.  Cbrt(±0) = ±0, Cbrt(±Inf) = ±Inf, and
// exact results such as Cbrt(27) = 3 raise no exception.
func (e *Env) Cbrt(a X80) X80 {
	a = a.canonical()
	switch {
	case a.exp() == 0x7FFF && a.frac()<<1 != 0:
		return e.propagateFloatX80NaN(a, a)
	case a.exp() == 0x7FFF || a.frac() == 0:
		return a
	}
	x := wideFromX80(a).abs()
	// x = m * 2^(3k) with m in [1, 8), and y ~ cbrt(m) * 2^k
	k := x.exp / 3
	if x.exp%3 < 0 {
		k--
	}
	m := x
	m.exp -= 3 * k
	y := wideFromFloat64(math.Cbrt(m.float64()), k)
	for range 3 { // Newton: y = (2y + x/y^2)/3, from 53 bits
		y = y.scale(1).add(x.div(y.mul(y))).divInt(3)
	}
	y.neg = a.sign()
	return e.roundExact(y, func(c wide) (int, bool) {
		ma, ea := scaledInt(a)
		mc, ec := scaledIntWide(c)
		return cmpScaled(ma, ea, mc.Exp(mc, big.NewInt(3), nil), 3*ec), true
	})
}

// ---- inverse functions without exact results ----

// Atan2 returns the arctangent, in radians, of y/x, using the signs of both
// to choose the quadrant; the result is in [-pi, pi].  The receiver of the
// X80 method is y: y.Atan2(x).  Special cases, as in IEEE 754 and C99:
//
//	Atan2(±0, x) = ±0 for x > 0 or x = +0, and ±pi for x < 0 or x = -0
//	Atan2(y, ±0) = +pi/2 for y > 0, and -pi/2 for y < 0
//	Atan2(±y, +Inf) = ±0 and Atan2(±y, -Inf) = ±pi for finite y > 0
//	Atan2(±Inf, x) = ±pi/2 for finite x
//	Atan2(±Inf, +Inf) = ±pi/4 and Atan2(±Inf, -Inf) = ±3pi/4
//	Atan2(y, x) = NaN if y or x is a NaN
func (e *Env) Atan2(y, x X80) X80 {
	y, x = y.canonical(), x.canonical()
	if y.IsNaN() || x.IsNaN() {
		return e.propagateFloatX80NaN(y, x)
	}
	yZero, xZero := y.frac() == 0, x.frac() == 0
	var z wide
	switch {
	case yZero && !x.sign():
		return y
	case yZero:
		z = wPi
	case xZero:
		z = wHalfPi
	case y.IsInf() && x.IsInf():
		z = wPiOver4
		if x.sign() {
			z = wPi.sub(wPiOver4)
		}
	case y.IsInf():
		z = wHalfPi
	case x.IsInf():
		if !x.sign() {
			return packFloatX80(y.sign(), 0, 0)
		}
		z = wPi
	default:
		z = atanW(wideFromX80(y).abs().div(wideFromX80(x).abs()))
		if x.sign() {
			z = wPi.sub(z)
		}
	}
	z.neg = y.sign()
	return z.round(e)
}

// Asinh returns the inverse hyperbolic sine of `a'.  Asinh(±0) = ±0 and
// Asinh(±Inf) = ±Inf.
func (e *Env) Asinh(a X80) X80 {
	a = a.canonical()
	aSig, aExp := a.frac(), a.exp()
	switch {
	case aExp == 0x7FFF && aSig<<1 != 0:
		return e.propagateFloatX80NaN(a, a)
	case aExp == 0x7FFF || aSig == 0:
		return a
	case aExp < 0x3FFF-32: // asinh(x) = x - x^3/6 + ... rounds to x
		return e.nudge(a, false)
	}
	// asinh(x) = ln(x + sqrt(x^2 + 1)); for |x| >= 2^-32 the argument of ln
	// is at least 1 + 2^-32, so ln loses no relative accuracy
	x := wideFromX80(a).abs()
	z := lnW(x.add(x.mul(x).add(wOne).sqrt()))
	z.neg = a.sign()
	return z.round(e)
}

// Acosh returns the inverse hyperbolic cosine of `a'.  Acosh(1) = +0,
// Acosh(+Inf) = +Inf, and Acosh(a) for a < 1 is NaN with the invalid
// exception.
func (e *Env) Acosh(a X80) X80 {
	a = a.canonical()
	aSig, aExp := a.frac(), a.exp()
	switch {
	case aExp == 0x7FFF && aSig<<1 != 0:
		return e.propagateFloatX80NaN(a, a)
	case a.sign() || !absGtOne(a) && !isAbsOne(a):
		e.Raise(ExceptionInvalid)
		return e.defaultNaN()
	case aExp == 0x7FFF:
		return a
	case isAbsOne(a):
		return X80Zero
	}
	// acosh(x) = ln(x + sqrt((x-1)(x+1))), with x-1 exact in the wide format
	x := wideFromX80(a)
	return lnW(x.add(x.sub(wOne).mul(x.add(wOne)).sqrt())).round(e)
}
