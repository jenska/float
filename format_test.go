package float

import (
	"fmt"
	"math"
	"math/big"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
)

// TestFormatterMatchesFloat64 checks the fmt verbs, widths and flags against
// float64 for values that float64 represents exactly: with an explicit
// precision, or the default precision of 'e' and 'f', both print the same
// correctly rounded digits.
func TestFormatterMatchesFloat64(t *testing.T) {
	values := []float64{0, math.Copysign(0, -1), 1, -1, 0.1, -2.5, 3.14159, 1e-5, 123456789.25,
		-6.02214076e23, 1e300, 5e-324, math.Inf(1), math.Inf(-1), math.NaN()}
	formats := []string{
		"%e", "%E", "%f", "%F", "%.3e", "%.0e", "%.10f", "%.0f", "%.4g", "%.17G", "%.1g",
		"%12.3f", "%-12.3f|", "%012.3f", "%+.2e", "% .2e", "%+012.4f", "%- 10.1f|", "%-012.2f|",
		"%+.3g", "% 08.2f", "%3.1f",
		"%x", "%X", "%.3x", "%.0X", "%.20x", "%+20.5x", "%-15x|", "%015.2x",
	}
	for _, v := range values {
		x := NewFromFloat64(v)
		for _, f := range formats {
			if got, want := fmt.Sprintf(f, x), fmt.Sprintf(f, v); got != want {
				t.Errorf("Sprintf(%q, %v) = %q, want %q as for float64", f, v, got, want)
			}
		}
	}
}

func TestFormatterVerbs(t *testing.T) {
	pi := X80Pi
	for _, c := range []struct {
		format string
		arg    any
		want   string
	}{
		// 'g', 'G' and 'v' without a precision are as short as String
		{"%v", pi, pi.String()},
		{"%g", pi.Neg(), pi.Neg().String()},
		{"%G", NewFromFloat64(1e-30), "1.0000000000000000833E-30"},
		{"%25v|", pi, "    3.1415926535897932385|"},
		{"%-25v|", pi, "3.1415926535897932385    |"},
		{"%+v", pi, "+3.1415926535897932385"},
		{"%v", X80InfPos, "+Inf"},
		{"% v", X80InfPos, " Inf"},
		{"%v", X80InfNeg, "-Inf"},
		{"%06v", X80InfNeg, "  -Inf"},
		{"%+v", X80NaN, "+NaN"},
		{"%06v", X80NaN, "   NaN"},
		// more digits than float64 can show
		{"%.25f", pi, "3.1415926535897932385128090"},
		{"%.20e", X80One.Div(Int64ToFloatX80(3)), "3.33333333333333333342e-01"},
		{"%b", X80One, "9223372036854775808p-63"},
		{"%v", []X80{X80One, X80MinusOne}, "[1 -1]"},
		{"%x", X80Pi, "0x1.921fb54442d1846ap+01"},
		{"%.3X", X80Pi.Neg(), "-0X1.922P+01"},
		{"%x", NewFromBits(0, 1), "0x1p-16445"},
		// unsupported verbs report the value like fmt does for float64
		{"%d", X80One, "%!d(float.X80=1)"},
		{"%s", X80One, "%!s(float.X80=1)"},
		{"%q", X80One, "%!q(float.X80=1)"},
	} {
		if got := fmt.Sprintf(c.format, c.arg); got != c.want {
			t.Errorf("Sprintf(%q, %v) = %q, want %q", c.format, c.arg, got, c.want)
		}
	}
}

// shortestTestValues returns random values of every class: normal values
// near 1 and across the whole range, subnormals and powers of two.
func shortestTestValues(n int) []X80 {
	r := rand.New(rand.NewPCG(17, 18))
	values := []X80{X80One, X80Pi, X80MinusOne, NewFromFloat64(0.1), packFloatX80(false, 0x7FFE, ^uint64(0)),
		packFloatX80(false, 1, 1<<63), packFloatX80(false, 0, 1<<62), packFloatX80(false, 0, 1)}
	for i := range n {
		switch i % 4 {
		case 0:
			values = append(values, randX80(r, 70))
		case 1:
			values = append(values, packFloatX80(r.IntN(2) == 0, 1+r.IntN(0x7FFE), r.Uint64()|1<<63))
		case 2:
			values = append(values, packFloatX80(r.IntN(2) == 0, 0, r.Uint64()>>(1+r.IntN(63))))
		case 3:
			values = append(values, packFloatX80(r.IntN(2) == 0, 1+r.IntN(0x7FFE), 1<<63))
		}
	}
	return values
}

// TestShortest checks that String and Text with a negative precision print
// the shortest decimal that Parse reads back as the same value.
func TestShortest(t *testing.T) {
	n := 3000
	if testing.Short() {
		n = 300
	}
	for _, a := range shortestTestValues(n) {
		s := a.String()
		if z, err := Parse(s); err != nil || z != a {
			t.Fatalf("Parse(%s.String() = %q) = %s, %v", a.Internal(), s, z.Internal(), err)
		}
		if z, err := Parse(a.Text('e', -1)); err != nil || z != a {
			t.Fatalf("Parse(%s.Text('e', -1) = %q) = %s, %v", a.Internal(), a.Text('e', -1), z.Internal(), err)
		}

		// a decimal with one digit less in the rounding interval of a would
		// be the truncation of the exact value to that many digits or the
		// next one up
		mant, _, _ := strings.Cut(strings.TrimPrefix(a.Text('e', -1), "-"), "e")
		if nd := len(strings.Replace(mant, ".", "", 1)); nd > 1 {
			exactMant, exactExp, _ := strings.Cut(strings.TrimPrefix(toBig(a).Text('e', 40), "-"), "e")
			e, _ := strconv.Atoi(exactExp)
			lo, _ := new(big.Int).SetString(strings.Replace(exactMant, ".", "", 1)[:nd-1], 10)
			for _, c := range []*big.Int{lo, new(big.Int).Add(lo, big.NewInt(1))} {
				shorter := fmt.Sprintf("%se%d", c, e-(nd-2)) // c has nd-1 digits
				if a.Signbit() {
					shorter = "-" + shorter
				}
				if z, _ := Parse(shorter); z == a {
					t.Fatalf("%s.String() = %q, but %q with fewer digits is the same value", a.Internal(), s, shorter)
				}
			}
		}

		// math/big uses the same algorithm and layout for normal values,
		// which have the same precision, except at powers of two, where it
		// does not narrow the rounding interval below the value
		if e := a.exp(); a.low != 1<<63 && e > 0x3FFF-1200 && e < 0x3FFF+1200 {
			for _, f := range []byte{'g', 'e', 'f'} {
				if got, want := a.Text(f, -1), toBig(a).Text(f, -1); got != want {
					t.Fatalf("%s.Text(%q, -1) = %q, want %q", a.Internal(), f, got, want)
				}
			}
		}
	}
}

// TestRoundShortestTruncated runs roundShortest with buffers far too short
// for the exact expansions: it must either produce the digits of the exact
// computation or report that the truncation leaves them uncertain.
func TestRoundShortestTruncated(t *testing.T) {
	n := 600
	if testing.Short() {
		n = 60
	}
	uncertainCount := 0
	for _, a := range shortestTestValues(n) {
		a = a.canonical()
		mant, exp := a.frac(), a.exp()-0x3FFF
		if a.exp() == 0 {
			exp++
		}
		m := exactDigits(exp)
		exact, upper, lower := &decimal{d: make([]byte, m)}, &decimal{d: make([]byte, m)}, &decimal{d: make([]byte, m)}
		if !roundShortest(exact, upper, lower, mant, exp) {
			t.Fatalf("roundShortest(%s) with exact buffers reports uncertain", a.Internal())
		}
		short, upper, lower := &decimal{d: make([]byte, 40)}, &decimal{d: make([]byte, 40)}, &decimal{d: make([]byte, 40)}
		if !roundShortest(short, upper, lower, mant, exp) {
			uncertainCount++
			continue
		}
		if string(short.d[:short.nd]) != string(exact.d[:exact.nd]) || short.dp != exact.dp {
			t.Fatalf("roundShortest(%s) = %s e%d with 40 digits, %s e%d exactly", a.Internal(),
				short.d[:short.nd], short.dp, exact.d[:exact.nd], exact.dp)
		}
	}
	t.Logf("%d values uncertain with 40 digits", uncertainCount)
}

func TestUncertain(t *testing.T) {
	digits := func(s string, trunc bool) *decimal {
		d := &decimal{d: make([]byte, 40), trunc: trunc}
		d.nd = copy(d.d, s)
		return d
	}
	for _, c := range []struct {
		d    *decimal
		want bool
	}{
		{digits("1234567890123456789012345678901234567890", false), false},
		{digits("1234567890123456789012345678901234567890", true), false},
		{digits("1234567890123456789012349999999999999123", true), true},  // carries into digit 24
		{digits("1234567890123456789012340000000000000123", true), true},  // borrow from digit 24
		{digits("1234567890123456789012349999999999990123", true), false}, // run broken
		{digits("12345678901234567890123", true), true},                   // trailing zeros trimmed
		{digits("12345678901234567890123", false), false},                 // exact
	} {
		if got := uncertain(c.d); got != c.want {
			t.Errorf("uncertain(%s, trunc=%v) = %v, want %v", c.d.d[:c.d.nd], c.d.trunc, got, c.want)
		}
	}
}

// TestTextHex compares the 'x' and 'X' formats with math/big, which uses
// the same layout and rounding, and checks that Parse reads them back.
func TestTextHex(t *testing.T) {
	values := append(shortestTestValues(2000), X80Zero, X80Zero.Neg())
	r := rand.New(rand.NewPCG(19, 20))
	for range 500 { // few significant bits, to exercise the shortest form
		values = append(values, packFloatX80(r.IntN(2) == 0, 1+r.IntN(0x7FFE), (r.Uint64()|1<<63)&^(1<<r.IntN(64)-1)))
	}
	for _, a := range values {
		b := toBig(a)
		for _, prec := range []int{-1, 0, 1, 2, 7, 15, 16, 20} {
			want := b.Text('x', prec)
			if got := a.Text('x', prec); got != want {
				t.Fatalf("%s.Text('x', %d) = %q, want %q", a.Internal(), prec, got, want)
			}
			if got := a.Text('X', prec); got != strings.ToUpper(want) {
				t.Fatalf("%s.Text('X', %d) = %q, want %q", a.Internal(), prec, got, strings.ToUpper(want))
			}
		}
		if z, err := Parse(a.Text('x', -1)); err != nil || z != a.canonical() {
			t.Fatalf("Parse(%q) = %s, %v; want %s", a.Text('x', -1), z.Internal(), err, a.Internal())
		}
	}
	for _, c := range []struct {
		a    X80
		prec int
		want string
	}{
		{X80InfPos, -1, "+Inf"},
		{X80InfNeg, 3, "-Inf"},
		{X80NaN, -1, "NaN"},
		{X80Zero, 2, "0x0.00p+00"},
		{packFloatX80(false, 0x7FFE, ^uint64(0)), 3, "0x1.000p+16384"},    // rounds up past the largest exponent
		{packFloatX80(false, 0x3FFF, 0x8400000000000000), 1, "0x1.0p+00"}, // tie, to the even digit 0
		{packFloatX80(false, 0x3FFF, 0x8C00000000000000), 1, "0x1.2p+00"}, // tie, to the even digit 2
		{packFloatX80(false, 0x3FFF, 0xC000000000000000), 0, "0x1p+01"},   // 1.5: tie, carrying to 2
	} {
		if got := c.a.Text('x', c.prec); got != c.want {
			t.Errorf("%s.Text('x', %d) = %q, want %q", c.a.Internal(), c.prec, got, c.want)
		}
	}
}

// TestTextBinary checks the 'b' format, which prints the significand as an
// integer: like math/big for normal values, and unnormalized for subnormal
// values, like strconv.
func TestTextBinary(t *testing.T) {
	for _, a := range shortestTestValues(500) {
		if a.exp() == 0 {
			continue
		}
		if got, want := a.Text('b', 0), toBig(a).Text('b', 0); got != want {
			t.Fatalf("%s.Text('b', 0) = %q, want %q", a.Internal(), got, want)
		}
	}
	for _, c := range []struct {
		a    X80
		want string
	}{
		{X80One, "9223372036854775808p-63"},
		{X80MinusOne.Scale(100), "-9223372036854775808p+37"},
		{packFloatX80(false, 0, 1), "1p-16445"},
		{packFloatX80(true, 0, 0), "-0p-16445"},
		{X80InfPos, "+Inf"},
	} {
		if got := c.a.Text('b', 0); got != c.want {
			t.Errorf("%s.Text('b', 0) = %q, want %q", c.a.Internal(), got, c.want)
		}
	}
}
