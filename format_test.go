package float

import (
	"fmt"
	"math"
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
		// 'g', 'G' and 'v' without a precision round-trip like String
		{"%v", pi, pi.String()},
		{"%g", pi.Neg(), pi.Neg().String()},
		{"%G", NewFromFloat64(1e-30), "1.00000000000000008334E-30"},
		{"%25v|", pi, "   3.14159265358979323851|"},
		{"%-25v|", pi, "3.14159265358979323851   |"},
		{"%+v", pi, "+3.14159265358979323851"},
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
		// unsupported verbs report the value like fmt does for float64
		{"%d", X80One, "%!d(float.X80=1)"},
		{"%s", X80One, "%!s(float.X80=1)"},
		{"%x", X80One, "%!x(float.X80=1)"},
	} {
		if got := fmt.Sprintf(c.format, c.arg); got != c.want {
			t.Errorf("Sprintf(%q, %v) = %q, want %q", c.format, c.arg, got, c.want)
		}
	}
}
