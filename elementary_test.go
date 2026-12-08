package float

// Tests of Pow, Atan2, Hypot, Cbrt, Asinh and Acosh (the one-argument
// functions are also in the transcendentals accuracy table) and of the
// comparison and sign helpers Cmp, Unordered, Min, Max, NextAfter,
// Copysign and IsInteger.

import (
	"math/big"
	"math/rand/v2"
	"testing"
)

var (
	x80SNaN   = newFromHexString("7FFFA000000000000000") // signaling NaN
	x80MaxX80 = newFromHexString("7FFEFFFFFFFFFFFFFFFF") // largest finite
	x80MinSub = newFromHexString("00000000000000000001") // smallest subnormal
	x80MaxSub = newFromHexString("00007FFFFFFFFFFFFFFF") // largest subnormal
	x80MinNrm = newFromHexString("00018000000000000000") // smallest normal
)

func f64(x float64) X80 { return (&Env{}).NewFromFloat64(x) }

// x80Of returns x rounded to nearest X80.
func x80Of(x *big.Float) X80 {
	z, err := (&Env{}).Parse(x.Text('e', 60))
	if err != nil {
		panic(err)
	}
	return z
}

// same reports whether a and b are both NaNs or have the same encoding.
func same(a, b X80) bool {
	return a.IsNaN() && b.IsNaN() || a == b
}

type binaryFunc struct {
	name string
	f    func(e *Env, a, b X80) X80
	ref  func(a, b *big.Float) *big.Float
	gen  func(r *rand.Rand) (X80, X80)
}

func refPow(a, b *big.Float) *big.Float {
	z := refExp(rf().Mul(b, refLn(rf().Abs(a))))
	if a.Sign() < 0 { // b is an odd or even integer
		if i, _ := b.Int(nil); i.Bit(0) == 1 {
			z.Neg(z)
		}
	}
	return z
}

func refAtan2(y, x *big.Float) *big.Float {
	z := refAtan(rf().Quo(rf().Abs(y), rf().Abs(x)))
	if x.Sign() < 0 {
		z.Sub(rf().Set(refPiBig()), z)
	}
	if y.Sign() < 0 {
		z.Neg(z)
	}
	return z
}

func refHypot(a, b *big.Float) *big.Float {
	return rf().Sqrt(rf().Add(rf().Mul(a, a), rf().Mul(b, b)))
}

var binaryFuncs = []binaryFunc{
	{"Pow", (*Env).Pow, refPow, func(r *rand.Rand) (X80, X80) {
		switch r.IntN(3) {
		case 0: // moderate base, any exponent that stays in range
			return logUniform(r, -64, 64, true), below(r, 200, false)
		case 1: // base near 1, large exponent
			return X80One.Add(logUniform(r, -60, -10, false)), logUniform(r, 0, 70, false)
		default: // negative base, integer exponent
			return logUniform(r, -20, 20, true).Neg(), f64(float64(r.IntN(801) - 400))
		}
	}},
	{"Atan2", (*Env).Atan2, refAtan2, func(r *rand.Rand) (X80, X80) {
		if r.IntN(2) == 0 {
			return below(r, 10, false), below(r, 10, false)
		}
		return logUniform(r, -16000, 16000, false), logUniform(r, -16000, 16000, false)
	}},
	{"Hypot", (*Env).Hypot, refHypot, func(r *rand.Rand) (X80, X80) {
		x := logUniform(r, -16440, 16383, false)
		return x, x.Scale(r.IntN(141) - 70).Mul(below(r, 2, false)) // around the shortcut at a 2^40 ratio
	}},
}

func TestBinaryAccuracy(t *testing.T) {
	n := 2000
	if testing.Short() {
		n = 200
	}
	for _, bf := range binaryFuncs {
		t.Run(bf.name, func(t *testing.T) {
			r := rand.New(rand.NewPCG(uint64(len(bf.name)), 7))
			worst, tested := 0.0, 0
			for range n {
				a, b := bf.gen(r)
				if a.IsZero() || b.IsZero() || a.IsInf() || b.IsInf() || a.IsNaN() || b.IsNaN() {
					continue
				}
				want := bf.ref(toBig(a), toBig(b))
				if want.Sign() == 0 || !inNormalRange(want) {
					continue
				}
				tested++
				if e := ulpErr(bf.f(&Env{}, a, b), want); e > worst {
					worst = e
					if e > 0.501 {
						t.Errorf("%s(%s, %s): error %.3f ulp", bf.name, a.Internal(), b.Internal(), e)
					}
				}
				for _, mode := range []int{RoundToZero, RoundDown, RoundUp} {
					w := new(big.Float).SetPrec(64).SetMode(bigModes[mode]).Set(want)
					if !inNormalRange(w) {
						continue
					}
					if got := bf.f(&Env{RoundingMode: mode}, a, b); toBig(got).Cmp(w) != 0 {
						t.Errorf("mode %d: %s(%s, %s) = %s, want %s", mode, bf.name, a.Internal(), b.Internal(), got.Internal(), w.Text('p', 0))
					}
				}
			}
			t.Logf("max error %.3f ulp in %d cases", worst, tested)
		})
	}
}

// TestExactResults checks that results that are exactly representable are
// returned exactly in every rounding mode without an exception.
func TestExactResults(t *testing.T) {
	pow3 := X80One
	for range 39 {
		pow3 = pow3.Mul(f64(3))
	}
	sub := X80One.Scale(-16437)
	tests := []struct {
		name string
		f    func(e *Env) X80
		want X80
	}{
		{"Pow(2, 10)", func(e *Env) X80 { return e.Pow(f64(2), f64(10)) }, f64(1024)},
		{"Pow(2, -3)", func(e *Env) X80 { return e.Pow(f64(2), f64(-3)) }, f64(0.125)},
		{"Pow(9, 0.5)", func(e *Env) X80 { return e.Pow(f64(9), f64(0.5)) }, f64(3)},
		{"Pow(4, 1.5)", func(e *Env) X80 { return e.Pow(f64(4), f64(1.5)) }, f64(8)},
		{"Pow(0.25, -1.5)", func(e *Env) X80 { return e.Pow(f64(0.25), f64(-1.5)) }, f64(8)},
		{"Pow(-2, 3)", func(e *Env) X80 { return e.Pow(f64(-2), f64(3)) }, f64(-8)},
		{"Pow(-3, 4)", func(e *Env) X80 { return e.Pow(f64(-3), f64(4)) }, f64(81)},
		{"Pow(10, 27)", func(e *Env) X80 { return e.Pow(f64(10), f64(27)) }, Pow10(27)},
		{"Pow(3, 39)", func(e *Env) X80 { return e.Pow(f64(3), f64(39)) }, pow3},
		{"Pow(81, 0.25)", func(e *Env) X80 { return e.Pow(f64(81), f64(0.25)) }, f64(3)},
		{"Pow(x, 1)", func(e *Env) X80 { return e.Pow(X80Pi, X80One) }, X80Pi},
		{"Hypot(3, 4)", func(e *Env) X80 { return e.Hypot(f64(3), f64(-4)) }, f64(5)},
		{"Hypot(5, 12)", func(e *Env) X80 { return e.Hypot(f64(-5), f64(12)) }, f64(13)},
		{"Hypot(3s, 4s)", func(e *Env) X80 { return e.Hypot(sub.Mul(f64(3)), sub.Mul(f64(4))) }, sub.Mul(f64(5))},
		{"Hypot(3b, 4b)", func(e *Env) X80 { return e.Hypot(X80One.Scale(16380), X80One.Scale(16380).Mul(f64(0.75))) }, X80One.Scale(16380).Mul(f64(1.25))},
		{"Cbrt(27)", func(e *Env) X80 { return e.Cbrt(f64(27)) }, f64(3)},
		{"Cbrt(-0.125)", func(e *Env) X80 { return e.Cbrt(f64(-0.125)) }, f64(-0.5)},
		{"Cbrt(3^39)", func(e *Env) X80 { return e.Cbrt(pow3) }, f64(1594323)},
		{"Cbrt(2^-16437)", func(e *Env) X80 { return e.Cbrt(sub) }, X80One.Scale(-5479)},
	}
	for _, tt := range tests {
		for mode := range bigModes {
			e := &Env{RoundingMode: mode}
			if got := tt.f(e); got != tt.want || e.Exception != 0 {
				t.Errorf("mode %d: %s = %s with exceptions %#x, want %s exactly", mode, tt.name, got.Internal(), e.Exception, tt.want.Internal())
			}
		}
	}
}

// TestPowMatchesArithmetic checks Pow against the basic operations whose
// results it must reproduce, flags included, in every rounding mode and
// precision.
func TestPowMatchesArithmetic(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	n := 300
	if testing.Short() {
		n = 50
	}
	for range n {
		x := logUniform(r, -100, 100, true)
		y := packFloatX80(r.IntN(2) == 0, 0x3FFF+r.IntN(41)-20, r.Uint64()&^(1<<43-1)|1<<63) // 21 bits
		for mode := range bigModes {
			for _, prec := range []int{32, 64, 80} {
				check := func(name string, got func(e *Env) X80, want func(e *Env) X80) {
					e1, e2 := &Env{RoundingMode: mode, RoundingPrecision: prec}, &Env{RoundingMode: mode, RoundingPrecision: prec}
					g, w := got(e1), want(e2)
					if g != w || e1.Exception != e2.Exception {
						t.Errorf("mode %d prec %d: %s = %s (%#x), want %s (%#x)", mode, prec, name, g.Internal(), e1.Exception, w.Internal(), e2.Exception)
					}
				}
				arg := x.Internal()
				check("Pow("+arg+", 2)", func(e *Env) X80 { return e.Pow(x, f64(2)) }, func(e *Env) X80 { return e.Mul(x, x) })
				check("Pow("+arg+", 0.5)", func(e *Env) X80 { return e.Pow(x, f64(0.5)) }, func(e *Env) X80 { return e.Sqrt(x) })
				check("Pow("+arg+", -1)", func(e *Env) X80 { return e.Pow(x, f64(-1)) }, func(e *Env) X80 { return e.Div(X80One, x) })
				check("Pow("+arg+", 1)", func(e *Env) X80 { return e.Pow(x, X80One) }, func(e *Env) X80 { return e.RoundToPrecision(x, prec) })
				// a^2 + b^2 with |b| < 2^-40 |a| lies strictly between |a|
				// and the next 64-bit value, like |a| + |a| 2^-90
				tiny := x.Scale(-40 - r.IntN(4000)).Mul(below(r, 1, false))
				check("Hypot("+arg+", "+tiny.Internal()+")", func(e *Env) X80 { return e.Hypot(tiny, x) },
					func(e *Env) X80 { return e.Add(x, x.Scale(-90)) })
				if prec == 80 {
					y3 := y.Mul(y).Mul(y)
					check("Cbrt("+y3.Internal()+")", func(e *Env) X80 { return e.Cbrt(y3) }, func(e *Env) X80 { return y })
				}
			}
		}
	}
}

func TestElementarySpecials(t *testing.T) {
	one, two, half, three := X80One, f64(2), f64(0.5), f64(3)
	negZero := X80Zero.Neg()
	nan := X80NaN
	pi := x80Of(refPiBig())
	piOver2 := x80Of(rf().Quo(refPiBig(), rInt(2)))
	piOver4 := x80Of(rf().Quo(refPiBig(), rInt(4)))
	pi3Over4 := x80Of(rf().Quo(rf().Mul(refPiBig(), rInt(3)), rInt(4)))
	const (
		inv, dz, ovf, unf, inx = ExceptionInvalid, ExceptionDivbyzero, ExceptionOverflow, ExceptionUnderflow, ExceptionInexact
	)
	e := &Env{}
	tests := []struct {
		name string
		got  func() X80
		want X80
		exc  int
	}{
		{"Pow(NaN, 0)", func() X80 { return e.Pow(nan, X80Zero) }, one, 0},
		{"Pow(NaN, -0)", func() X80 { return e.Pow(nan, negZero) }, one, 0},
		{"Pow(1, NaN)", func() X80 { return e.Pow(one, nan) }, one, 0},
		{"Pow(sNaN, 0)", func() X80 { return e.Pow(x80SNaN, X80Zero) }, nan, inv},
		{"Pow(1, sNaN)", func() X80 { return e.Pow(one, x80SNaN) }, nan, inv},
		{"Pow(2, NaN)", func() X80 { return e.Pow(two, nan) }, nan, 0},
		{"Pow(NaN, 2)", func() X80 { return e.Pow(nan, two) }, nan, 0},
		{"Pow(-0, -3)", func() X80 { return e.Pow(negZero, three.Neg()) }, X80InfNeg, dz},
		{"Pow(+0, -3)", func() X80 { return e.Pow(X80Zero, three.Neg()) }, X80InfPos, dz},
		{"Pow(-0, -2)", func() X80 { return e.Pow(negZero, two.Neg()) }, X80InfPos, dz},
		{"Pow(-0, -0.5)", func() X80 { return e.Pow(negZero, half.Neg()) }, X80InfPos, dz},
		{"Pow(-0, -Inf)", func() X80 { return e.Pow(negZero, X80InfNeg) }, X80InfPos, 0},
		{"Pow(-0, 3)", func() X80 { return e.Pow(negZero, three) }, negZero, 0},
		{"Pow(-0, 2)", func() X80 { return e.Pow(negZero, two) }, X80Zero, 0},
		{"Pow(-0, 0.5)", func() X80 { return e.Pow(negZero, half) }, X80Zero, 0},
		{"Pow(-0, +Inf)", func() X80 { return e.Pow(negZero, X80InfPos) }, X80Zero, 0},
		{"Pow(-1, +Inf)", func() X80 { return e.Pow(X80MinusOne, X80InfPos) }, one, 0},
		{"Pow(-1, -Inf)", func() X80 { return e.Pow(X80MinusOne, X80InfNeg) }, one, 0},
		{"Pow(2, +Inf)", func() X80 { return e.Pow(two, X80InfPos) }, X80InfPos, 0},
		{"Pow(-0.5, +Inf)", func() X80 { return e.Pow(half.Neg(), X80InfPos) }, X80Zero, 0},
		{"Pow(-2, -Inf)", func() X80 { return e.Pow(two.Neg(), X80InfNeg) }, X80Zero, 0},
		{"Pow(0.5, -Inf)", func() X80 { return e.Pow(half, X80InfNeg) }, X80InfPos, 0},
		{"Pow(+Inf, 0.5)", func() X80 { return e.Pow(X80InfPos, half) }, X80InfPos, 0},
		{"Pow(+Inf, -2)", func() X80 { return e.Pow(X80InfPos, two.Neg()) }, X80Zero, 0},
		{"Pow(-Inf, 3)", func() X80 { return e.Pow(X80InfNeg, three) }, X80InfNeg, 0},
		{"Pow(-Inf, 2)", func() X80 { return e.Pow(X80InfNeg, two) }, X80InfPos, 0},
		{"Pow(-Inf, -3)", func() X80 { return e.Pow(X80InfNeg, three.Neg()) }, negZero, 0},
		{"Pow(-Inf, -0.5)", func() X80 { return e.Pow(X80InfNeg, half.Neg()) }, X80Zero, 0},
		{"Pow(-2, 0.5)", func() X80 { return e.Pow(two.Neg(), half) }, nan, inv},
		{"Pow(-Inf... finite -2, 1e30)", func() X80 { return e.Pow(two.Neg(), f64(1e30)) }, X80InfPos, ovf | inx},
		{"Pow(2, 20000)", func() X80 { return e.Pow(two, f64(20000)) }, X80InfPos, ovf | inx},
		{"Pow(3, 20000)", func() X80 { return e.Pow(three, f64(20000)) }, X80InfPos, ovf | inx},
		{"Pow(-3, 20001)", func() X80 { return e.Pow(three.Neg(), f64(20001)) }, X80InfNeg, ovf | inx},
		{"Pow(3, -20000)", func() X80 { return e.Pow(three, f64(-20000)) }, X80Zero, unf | inx},
		{"Pow(-3, -20001)", func() X80 { return e.Pow(three.Neg(), f64(-20001)) }, negZero, unf | inx},
		{"Pow(2, -16445)", func() X80 { return e.Pow(two, f64(-16445)) }, x80MinSub, 0},

		{"Hypot(Inf, NaN)", func() X80 { return e.Hypot(X80InfPos, nan) }, X80InfPos, 0},
		{"Hypot(NaN, -Inf)", func() X80 { return e.Hypot(nan, X80InfNeg) }, X80InfPos, 0},
		{"Hypot(sNaN, Inf)", func() X80 { return e.Hypot(x80SNaN, X80InfPos) }, nan, inv},
		{"Hypot(NaN, 1)", func() X80 { return e.Hypot(nan, one) }, nan, 0},
		{"Hypot(-0, -3)", func() X80 { return e.Hypot(negZero, three.Neg()) }, three, 0},
		{"Hypot(-0, -0)", func() X80 { return e.Hypot(negZero, negZero) }, X80Zero, 0},
		{"Hypot(max, max)", func() X80 { return e.Hypot(x80MaxX80, x80MaxX80) }, X80InfPos, ovf | inx},
		{"Hypot(max, 1)", func() X80 { return e.Hypot(x80MaxX80, one) }, x80MaxX80, inx},
		{"Hypot(minsub, minsub)", func() X80 { return e.Hypot(x80MinSub, x80MinSub) }, x80MinSub, unf | inx},

		{"Cbrt(-0)", func() X80 { return e.Cbrt(negZero) }, negZero, 0},
		{"Cbrt(-Inf)", func() X80 { return e.Cbrt(X80InfNeg) }, X80InfNeg, 0},
		{"Cbrt(NaN)", func() X80 { return e.Cbrt(nan) }, nan, 0},
		{"Cbrt(sNaN)", func() X80 { return e.Cbrt(x80SNaN) }, nan, inv},

		{"Atan2(+0, +0)", func() X80 { return e.Atan2(X80Zero, X80Zero) }, X80Zero, 0},
		{"Atan2(-0, +0)", func() X80 { return e.Atan2(negZero, X80Zero) }, negZero, 0},
		{"Atan2(-0, 1)", func() X80 { return e.Atan2(negZero, one) }, negZero, 0},
		{"Atan2(+0, -0)", func() X80 { return e.Atan2(X80Zero, negZero) }, pi, inx},
		{"Atan2(-0, -1)", func() X80 { return e.Atan2(negZero, X80MinusOne) }, pi.Neg(), inx},
		{"Atan2(1, -0)", func() X80 { return e.Atan2(one, negZero) }, piOver2, inx},
		{"Atan2(-1, +0)", func() X80 { return e.Atan2(X80MinusOne, X80Zero) }, piOver2.Neg(), inx},
		{"Atan2(1, +Inf)", func() X80 { return e.Atan2(one, X80InfPos) }, X80Zero, 0},
		{"Atan2(-1, +Inf)", func() X80 { return e.Atan2(X80MinusOne, X80InfPos) }, negZero, 0},
		{"Atan2(-1, -Inf)", func() X80 { return e.Atan2(X80MinusOne, X80InfNeg) }, pi.Neg(), inx},
		{"Atan2(Inf, 1)", func() X80 { return e.Atan2(X80InfPos, one) }, piOver2, inx},
		{"Atan2(-Inf, -1)", func() X80 { return e.Atan2(X80InfNeg, X80MinusOne) }, piOver2.Neg(), inx},
		{"Atan2(Inf, Inf)", func() X80 { return e.Atan2(X80InfPos, X80InfPos) }, piOver4, inx},
		{"Atan2(-Inf, -Inf)", func() X80 { return e.Atan2(X80InfNeg, X80InfNeg) }, pi3Over4.Neg(), inx},
		{"Atan2(1, 1)", func() X80 { return e.Atan2(one, one) }, piOver4, inx},
		{"Atan2(NaN, 1)", func() X80 { return e.Atan2(nan, one) }, nan, 0},
		{"Atan2(Inf, NaN)", func() X80 { return e.Atan2(X80InfPos, nan) }, nan, 0},
		{"Atan2(sNaN, 1)", func() X80 { return e.Atan2(x80SNaN, one) }, nan, inv},

		{"Asinh(-0)", func() X80 { return e.Asinh(negZero) }, negZero, 0},
		{"Asinh(-Inf)", func() X80 { return e.Asinh(X80InfNeg) }, X80InfNeg, 0},
		{"Asinh(NaN)", func() X80 { return e.Asinh(nan) }, nan, 0},
		{"Asinh(sNaN)", func() X80 { return e.Asinh(x80SNaN) }, nan, inv},
		{"Acosh(1)", func() X80 { return e.Acosh(one) }, X80Zero, 0},
		{"Acosh(+Inf)", func() X80 { return e.Acosh(X80InfPos) }, X80InfPos, 0},
		{"Acosh(0.5)", func() X80 { return e.Acosh(half) }, nan, inv},
		{"Acosh(-0)", func() X80 { return e.Acosh(negZero) }, nan, inv},
		{"Acosh(-1)", func() X80 { return e.Acosh(X80MinusOne) }, nan, inv},
		{"Acosh(-Inf)", func() X80 { return e.Acosh(X80InfNeg) }, nan, inv},
		{"Acosh(NaN)", func() X80 { return e.Acosh(nan) }, nan, 0},
		{"Acosh(sNaN)", func() X80 { return e.Acosh(x80SNaN) }, nan, inv},

		{"Min(-0, +0)", func() X80 { return e.Min(negZero, X80Zero) }, negZero, 0},
		{"Min(+0, -0)", func() X80 { return e.Min(X80Zero, negZero) }, negZero, 0},
		{"Max(-0, +0)", func() X80 { return e.Max(negZero, X80Zero) }, X80Zero, 0},
		{"Max(+0, -0)", func() X80 { return e.Max(X80Zero, negZero) }, X80Zero, 0},
		{"Min(1, 2)", func() X80 { return e.Min(one, two) }, one, 0},
		{"Max(1, 2)", func() X80 { return e.Max(one, two) }, two, 0},
		{"Min(-Inf, 3)", func() X80 { return e.Min(X80InfNeg, three) }, X80InfNeg, 0},
		{"Max(-Inf, 3)", func() X80 { return e.Max(X80InfNeg, three) }, three, 0},
		{"Min(1, NaN)", func() X80 { return e.Min(one, nan) }, nan, 0},
		{"Max(NaN, 1)", func() X80 { return e.Max(nan, one) }, nan, 0},
		{"Min(sNaN, 1)", func() X80 { return e.Min(x80SNaN, one) }, nan, inv},

		{"NextAfter(1, 2)", func() X80 { return e.NextAfter(one, two) }, newFromHexString("3FFF8000000000000001"), 0},
		{"NextAfter(1, 0)", func() X80 { return e.NextAfter(one, X80Zero) }, newFromHexString("3FFEFFFFFFFFFFFFFFFF"), 0},
		{"NextAfter(-1, 0)", func() X80 { return e.NextAfter(X80MinusOne, X80Zero) }, newFromHexString("BFFEFFFFFFFFFFFFFFFF"), 0},
		{"NextAfter(-1, -Inf)", func() X80 { return e.NextAfter(X80MinusOne, X80InfNeg) }, newFromHexString("BFFF8000000000000001"), 0},
		{"NextAfter(1, 1)", func() X80 { return e.NextAfter(one, one) }, one, 0},
		{"NextAfter(-0, +0)", func() X80 { return e.NextAfter(negZero, X80Zero) }, X80Zero, 0},
		{"NextAfter(0, 1)", func() X80 { return e.NextAfter(X80Zero, one) }, x80MinSub, unf | inx},
		{"NextAfter(-0, -1)", func() X80 { return e.NextAfter(negZero, X80MinusOne) }, x80MinSub.Neg(), unf | inx},
		{"NextAfter(+0, -1)", func() X80 { return e.NextAfter(X80Zero, X80MinusOne) }, x80MinSub.Neg(), unf | inx},
		{"NextAfter(minsub, 0)", func() X80 { return e.NextAfter(x80MinSub, X80Zero) }, X80Zero, unf | inx},
		{"NextAfter(-minsub, 0)", func() X80 { return e.NextAfter(x80MinSub.Neg(), X80Zero) }, negZero, unf | inx},
		{"NextAfter(minnormal, 0)", func() X80 { return e.NextAfter(x80MinNrm, X80Zero) }, x80MaxSub, unf | inx},
		{"NextAfter(maxsub, 1)", func() X80 { return e.NextAfter(x80MaxSub, one) }, x80MinNrm, 0},
		{"NextAfter(max, Inf)", func() X80 { return e.NextAfter(x80MaxX80, X80InfPos) }, X80InfPos, ovf | inx},
		{"NextAfter(-max, -Inf)", func() X80 { return e.NextAfter(x80MaxX80.Neg(), X80InfNeg) }, X80InfNeg, ovf | inx},
		{"NextAfter(Inf, 0)", func() X80 { return e.NextAfter(X80InfPos, X80Zero) }, x80MaxX80, 0},
		{"NextAfter(NaN, 1)", func() X80 { return e.NextAfter(nan, one) }, nan, 0},
		{"NextAfter(1, sNaN)", func() X80 { return e.NextAfter(one, x80SNaN) }, nan, inv},
	}
	for _, tt := range tests {
		e.Exception = 0
		if got := tt.got(); !same(got, tt.want) || e.Exception != tt.exc {
			t.Errorf("%s = %s with exceptions %#x, want %s with %#x", tt.name, got.Internal(), e.Exception, tt.want.Internal(), tt.exc)
		}
	}
}

// TestNextAfterSteps checks that NextAfter steps to the adjacent value in
// both directions.
func TestNextAfterSteps(t *testing.T) {
	r := rand.New(rand.NewPCG(8, 9))
	e := &Env{}
	for range 10000 {
		x := logUniform(r, -16445, 16384, false)
		up := e.NextAfter(x, X80InfPos)
		if x.Cmp(up) >= 0 || e.NextAfter(up, X80InfNeg) != x && !x.IsZero() {
			t.Fatalf("NextAfter(%s, +Inf) = %s", x.Internal(), up.Internal())
		}
		if up.IsInf() {
			continue
		}
		// no value lies strictly between x and up: their distance is
		// one ulp of the smaller magnitude
		d := rf().Sub(toBig(up), toBig(x))
		lo := x
		if x.sign() {
			lo = up
		}
		exp := max(int(lo.exp()), 1) - 0x3FFF - 63
		if want := rf().SetMantExp(rInt(1), exp); d.Cmp(want) != 0 {
			t.Fatalf("NextAfter(%s, +Inf) = %s, %s apart", x.Internal(), up.Internal(), d.Text('p', 0))
		}
	}
}

func TestCmpAndUnordered(t *testing.T) {
	values := []X80{
		X80NaN, x80SNaN, X80InfNeg, x80MaxX80.Neg(), X80MinusOne, x80MinNrm.Neg(), x80MaxSub.Neg(), x80MinSub.Neg(),
		X80Zero.Neg(), X80Zero, x80MinSub, x80MaxSub, x80MinNrm, newFromHexString("00018000000000000001"),
		X80One, newFromHexString("3FFF8000000000000001"), X80Pi, x80MaxX80, X80InfPos,
		newFromHexString("00008000000000000000"), // pseudo-denormal, equals x80MinNrm
		newFromHexString("3FFF0000000000000000"), // unnormal zero
	}
	key := func(a X80) *big.Float {
		if a.IsNaN() {
			return nil
		}
		return toBig(a.canonical())
	}
	for _, a := range values {
		for _, b := range values {
			ka, kb := key(a), key(b)
			want := 0
			switch {
			case ka == nil && kb == nil:
			case ka == nil:
				want = -1
			case kb == nil:
				want = 1
			default:
				want = ka.Cmp(kb)
			}
			ClearExceptions()
			if got := a.Cmp(b); got != want || GetExceptions() != 0 {
				t.Errorf("%s.Cmp(%s) = %d with exceptions %#x, want %d", a.Internal(), b.Internal(), got, GetExceptions(), want)
			}
			e := &Env{}
			wantExc := 0
			if a.IsSignalingNaN() || b.IsSignalingNaN() {
				wantExc = ExceptionInvalid
			}
			if got := e.Unordered(a, b); got != (ka == nil || kb == nil) || e.Exception != wantExc {
				t.Errorf("Unordered(%s, %s) = %t with exceptions %#x", a.Internal(), b.Internal(), got, e.Exception)
			}
		}
	}
}

func TestCopysignAndIsInteger(t *testing.T) {
	if got := X80One.Copysign(X80Zero.Neg()); got != X80MinusOne {
		t.Errorf("Copysign(1, -0) = %s", got.Internal())
	}
	if got := X80MinusOne.Copysign(X80NaN); got != X80One {
		t.Errorf("Copysign(-1, NaN) = %s", got.Internal())
	}
	if got := x80SNaN.Copysign(X80MinusOne); !got.IsSignalingNaN() || got != x80SNaN.Neg() {
		t.Errorf("Copysign(sNaN, -1) = %s, want the negated signaling NaN", got.Internal())
	}
	for _, tt := range []struct {
		a    X80
		want bool
	}{
		{X80Zero, true}, {X80Zero.Neg(), true}, {X80One, true}, {f64(-1024), true},
		{X80One.Scale(70), true}, {x80MaxX80, true}, {f64(0.5), false}, {f64(-2.5), false},
		{newFromHexString("3FFF8000000000000001"), false}, {newFromHexString("403EFFFFFFFFFFFFFFFF"), true},
		{newFromHexString("403DFFFFFFFFFFFFFFFF"), false}, {x80MinSub, false},
		{X80InfPos, false}, {X80NaN, false}, {x80SNaN, false},
		{newFromHexString("40000000000000000000"), true}, // unnormal zero
	} {
		if got := tt.a.IsInteger(); got != tt.want {
			t.Errorf("%s.IsInteger() = %t, want %t", tt.a.Internal(), got, tt.want)
		}
	}
}
