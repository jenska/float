package float

// Eq returns true if the extended double-precision floating-point value `a' is
// equal to the corresponding value `b', and false otherwise.  The comparison is
// performed according to the IEC/IEEE Standard for Binary Floating-Point
// Arithmetic.
func (e *Env) Eq(a X80, b X80) bool {
	a, b = a.canonical(), b.canonical()
	if (a.exp() == 0x7FFF && a.frac()<<1 != 0) || (b.exp() == 0x7FFF && b.frac()<<1 != 0) {
		if a.IsSignalingNaN() || b.IsSignalingNaN() {
			e.Raise(ExceptionInvalid)
		}
		return false
	}
	return a.low == b.low && (a.high == b.high || (a.low == 0 && (a.high|b.high)<<1 == 0))
}

// Gt returns true if the extended double-precision floating-point value `a' is greater
// than the corresponding value `b', and false otherwise.  The invalid exception
// is raised if either operand is a NaN.
func (e *Env) Gt(a X80, b X80) bool {
	return e.Lt(b, a)
}

// Le returns true if the extended double-precision floating-point value `a' is less than or
// equal to the corresponding value `b', and false otherwise.
func (e *Env) Le(a X80, b X80) bool {
	a, b = a.canonical(), b.canonical()
	if (a.exp() == 0x7FFF && a.frac()<<1 != 0) || (b.exp() == 0x7FFF && b.frac()<<1 != 0) {
		e.Raise(ExceptionInvalid)
		return false
	}
	aSign, bSign := a.sign(), b.sign()
	if aSign != bSign {
		return aSign || ((a.high|b.high)<<1 == 0 && (a.low|b.low) == 0)
	}
	if aSign {
		return le128(uint64(b.high), b.low, uint64(a.high), a.low)
	}
	return le128(uint64(a.high), a.low, uint64(b.high), b.low)
}

// Ge returns true if the extended double-precision floating-point value `a' is greater than or
// equal to the corresponding value `b', and false otherwise.  The invalid
// exception is raised if either operand is a NaN.
func (e *Env) Ge(a X80, b X80) bool {
	return e.Le(b, a)
}

// Lt returns true if the extended double-precision floating-point value `a' is
// less than the corresponding value `b', and false otherwise.  The comparison
// is performed according to the IEC/IEEE Standard for Binary Floating-Point
// Arithmetic.
func (e *Env) Lt(a X80, b X80) bool {
	a, b = a.canonical(), b.canonical()
	if (a.exp() == 0x7FFF && a.frac()<<1 != 0) || (b.exp() == 0x7FFF && b.frac()<<1 != 0) {
		e.Raise(ExceptionInvalid)
		return false
	}
	aSign, bSign := a.sign(), b.sign()
	if aSign != bSign {
		return aSign && ((a.high|b.high)<<1 != 0 || (a.low|b.low) != 0)
	}
	if aSign {
		return lt128(uint64(b.high), b.low, uint64(a.high), a.low)
	}
	return lt128(uint64(a.high), a.low, uint64(b.high), b.low)
}

// EqSignaling returns true if the extended double-precision floating-point value `a' is equal
// to the corresponding value `b', and false otherwise.  The invalid exception is
// raised if either operand is a NaN.  Otherwise, the comparison is performed
// according to the IEC/IEEE Standard for Binary Floating-Point Arithmetic.
func (e *Env) EqSignaling(a X80, b X80) bool {
	a, b = a.canonical(), b.canonical()
	if (a.exp() == 0x7FFF && a.frac()<<1 != 0) || (b.exp() == 0x7FFF && b.frac()<<1 != 0) {
		e.Raise(ExceptionInvalid)
		return false
	}
	return a.low == b.low && (a.high == b.high || (a.low == 0 && (a.high|b.high)<<1 == 0))
}

// GtQuiet returns true if the extended double-precision floating-point value `a' is
// greater than the corresponding value `b', and false otherwise.  Quiet NaNs
// do not cause an exception.  Otherwise, the comparison is performed according
// to the IEC/IEEE Standard for Binary Floating-Point Arithmetic.
func (e *Env) GtQuiet(a X80, b X80) bool {
	return e.LtQuiet(b, a)
}

// LeQuiet returns true if the extended double-precision floating-point value `a' is less
// than or equal to the corresponding value `b', and false otherwise.  Quiet NaNs
// do not cause an exception.  Otherwise, the comparison is performed according
// to the IEC/IEEE Standard for Binary Floating-Point Arithmetic.
func (e *Env) LeQuiet(a X80, b X80) bool {
	a, b = a.canonical(), b.canonical()
	if (a.exp() == 0x7FFF && a.frac()<<1 != 0) || (b.exp() == 0x7FFF && b.frac()<<1 != 0) {
		if a.IsSignalingNaN() || b.IsSignalingNaN() {
			e.Raise(ExceptionInvalid)
		}
		return false
	}
	aSign, bSign := a.sign(), b.sign()
	if aSign != bSign {
		return aSign || ((a.high|b.high)<<1 == 0 && (a.low|b.low) == 0)
	}
	if aSign {
		return le128(uint64(b.high), b.low, uint64(a.high), a.low)
	}
	return le128(uint64(a.high), a.low, uint64(b.high), b.low)
}

// GeQuiet returns true if the extended double-precision floating-point value `a' is greater
// than or equal to the corresponding value `b', and false otherwise.  Quiet NaNs
// do not cause an exception.  Otherwise, the comparison is performed according
// to the IEC/IEEE Standard for Binary Floating-Point Arithmetic.
func (e *Env) GeQuiet(a X80, b X80) bool {
	return e.LeQuiet(b, a)
}

// LtQuiet returns true if the extended double-precision floating-point value `a' is less
// than the corresponding value `b', and false otherwise.  Quiet NaNs do not cause
// an exception.  Otherwise, the comparison is performed according to the
// IEC/IEEE Standard for Binary Floating-Point Arithmetic.
func (e *Env) LtQuiet(a X80, b X80) bool {
	a, b = a.canonical(), b.canonical()
	if (a.exp() == 0x7FFF && a.frac()<<1 != 0) || (b.exp() == 0x7FFF && b.frac()<<1 != 0) {
		if a.IsSignalingNaN() || b.IsSignalingNaN() {
			e.Raise(ExceptionInvalid)
		}
		return false
	}
	aSign, bSign := a.sign(), b.sign()
	if aSign != bSign {
		return aSign && (((a.high|b.high)<<1 != 0) || (a.low|b.low) != 0)
	}
	if aSign {
		return lt128(uint64(b.high), b.low, uint64(a.high), a.low)
	}
	return lt128(uint64(a.high), a.low, uint64(b.high), b.low)
}

// isNaNCanonical reports whether the canonical a is a NaN.
func isNaNCanonical(a X80) bool { return a.exp() == 0x7FFF && a.frac()<<1 != 0 }

// cmpOrdered returns -1, 0 or +1 as the canonical non-NaN a is less than,
// equal to or greater than b, with -0 equal to +0.
func cmpOrdered(a, b X80) int {
	// zeros count as positive; canonical magnitudes order by exponent, then
	// significand, with subnormals at exponent 0 and infinities at 0x7FFF
	aNeg := a.sign() && (a.exp() != 0 || a.frac() != 0)
	bNeg := b.sign() && (b.exp() != 0 || b.frac() != 0)
	if aNeg != bNeg {
		if aNeg {
			return -1
		}
		return 1
	}
	c := cmpInt(a.exp(), b.exp())
	if c == 0 {
		c = cmpUint(a.frac(), b.frac())
	}
	if aNeg {
		c = -c
	}
	return c
}

// Cmp compares a and b and returns -1, 0 or +1 as a is less than, equal to
// or greater than b, like cmp.Compare for float64: a NaN is less than any
// other value and equal to every NaN, and -0 equals +0.  It raises no
// exception, so that it can order values, as in slices.SortFunc(s, X80.Cmp).
// Use Lt, Eq and the other comparisons for the IEEE 754 predicates.
func (a X80) Cmp(b X80) int {
	a, b = a.canonical(), b.canonical()
	aNaN, bNaN := isNaNCanonical(a), isNaNCanonical(b)
	switch {
	case aNaN && bNaN:
		return 0
	case aNaN:
		return -1
	case bNaN:
		return 1
	}
	return cmpOrdered(a, b)
}

// Unordered reports whether a or b is a NaN, so that they compare neither
// less, equal nor greater: the IEEE 754 compareQuietUnordered predicate.  A
// signaling NaN raises the invalid exception.
func (e *Env) Unordered(a, b X80) bool {
	a, b = a.canonical(), b.canonical()
	if isNaNCanonical(a) || isNaNCanonical(b) {
		if a.IsSignalingNaN() || b.IsSignalingNaN() {
			e.Raise(ExceptionInvalid)
		}
		return true
	}
	return false
}

// Min returns the smaller of a and b, like Go's built-in min for float64:
// if either is a NaN the result is a NaN, and -0 is smaller than +0.  This is
// the IEEE 754-2019 minimum operation; a signaling NaN raises the invalid
// exception.
func (e *Env) Min(a, b X80) X80 {
	return e.minMax(a, b, -1)
}

// Max returns the larger of a and b, like Go's built-in max for float64: if
// either is a NaN the result is a NaN, and +0 is larger than -0.  This is
// the IEEE 754-2019 maximum operation; a signaling NaN raises the invalid
// exception.
func (e *Env) Max(a, b X80) X80 {
	return e.minMax(a, b, 1)
}

// minMax returns a or b, whichever compares as want (-1 for the smaller, +1
// for the larger), propagating NaNs.
func (e *Env) minMax(a, b X80, want int) X80 {
	a, b = a.canonical(), b.canonical()
	if isNaNCanonical(a) || isNaNCanonical(b) {
		return e.propagateFloatX80NaN(a, b)
	}
	c := cmpOrdered(a, b)
	if c == 0 { // equal, or zeros of either sign: order -0 below +0
		c = cmpInt(x1i(b.sign()), x1i(a.sign()))
	}
	if c == want {
		return a
	}
	return b
}

func x1i(x bool) int { return int(x1(x)) }

// NextAfter returns the next X80 value after a in the direction of b; if a
// equals b, it returns b. NaNs propagate.  As in C99, the overflow and
// inexact exceptions are raised if a is finite and the result infinite, and
// the underflow and inexact exceptions if the result is subnormal or zero
// and a differs from b.  The step is one unit in the last place of the full
// 64-bit significand, regardless of the rounding precision.
func (e *Env) NextAfter(a, b X80) X80 {
	a, b = a.canonical(), b.canonical()
	if isNaNCanonical(a) || isNaNCanonical(b) {
		return e.propagateFloatX80NaN(a, b)
	}
	c := cmpOrdered(a, b)
	if c == 0 {
		return b
	}
	if a.exp() == 0 && a.frac() == 0 { // smallest subnormal toward b
		e.Raise(ExceptionUnderflow | ExceptionInexact)
		return packFloatX80(b.sign(), 0, 1)
	}
	// Step the magnitude, as exponent:fraction in base 2^63, which counts
	// the finite values and +Inf in order: subnormals have exponent 0.
	exp, frac := a.exp(), a.frac()&(1<<63-1)
	if (c < 0) != a.sign() { // away from zero
		if frac++; frac == 1<<63 {
			exp, frac = exp+1, 0
		}
	} else if frac == 0 {
		exp, frac = exp-1, 1<<63-1
	} else {
		frac--
	}
	if exp != 0 {
		frac |= 1 << 63
	}
	z := packFloatX80(a.sign(), exp, frac)
	switch {
	case exp == 0x7FFF && a.exp() != 0x7FFF:
		e.Raise(ExceptionOverflow | ExceptionInexact)
	case exp == 0:
		e.Raise(ExceptionUnderflow | ExceptionInexact)
	}
	return z
}
