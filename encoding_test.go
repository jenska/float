package float

import (
	"encoding"
	"encoding/json"
	"errors"
	"strconv"
	"testing"
)

var (
	_ encoding.TextMarshaler   = X80{}
	_ encoding.TextAppender    = X80{}
	_ encoding.TextUnmarshaler = (*X80)(nil)
)

func TestTextRoundTrip(t *testing.T) {
	n := 2000
	if testing.Short() {
		n = 200
	}
	for _, a := range shortestTestValues(n) {
		text, err := a.MarshalText()
		if err != nil || string(text) != a.String() {
			t.Fatalf("%s.MarshalText() = %q, %v; want %q", a.Internal(), text, err, a.String())
		}
		appended, _ := a.AppendText([]byte("x="))
		if string(appended) != "x="+string(text) {
			t.Fatalf("%s.AppendText(\"x=\") = %q", a.Internal(), appended)
		}
		var z X80
		if err := z.UnmarshalText(text); err != nil || z != a.canonical() {
			t.Fatalf("UnmarshalText(%q) = %s, %v; want %s", text, z.Internal(), err, a.Internal())
		}
	}
}

func TestTextSpecials(t *testing.T) {
	negZero := X80Zero.Neg()
	for _, c := range []struct {
		a    X80
		text string
		back X80 // the value UnmarshalText returns
	}{
		{X80Zero, "0", X80Zero},
		{negZero, "-0", negZero},
		{X80InfPos, "+Inf", X80InfPos},
		{X80InfNeg, "-Inf", X80InfNeg},
		{X80NaN, "NaN", X80NaN},
		// NaN payloads and signs are not kept
		{NewFromBits(0xFFFF, 0xC000000000000123), "NaN", X80NaN},
		// non-canonical encodings decode to the canonical one
		{NewFromBits(0x3FFF, 0x4000000000000000), "0.5", NewFromBits(0x3FFE, 1<<63)},
	} {
		text, _ := c.a.MarshalText()
		var z X80
		if err := z.UnmarshalText(text); string(text) != c.text || err != nil || z != c.back {
			t.Errorf("%s: text %q, decoded %s, %v; want %q and %s", c.a.Internal(), text, z.Internal(), err, c.text, c.back.Internal())
		}
	}
}

func TestUnmarshalTextInput(t *testing.T) {
	// any input Parse accepts, rounded to nearest even
	for _, c := range []struct {
		text string
		want X80
	}{
		{"1", X80One},
		{"-0.5e1", Int64ToFloatX80(-5)},
		{"0x1.8p1", Int64ToFloatX80(3)},
		{"infinity", X80InfPos},
		{"3.1415926535897932384626433832795028841971", X80Pi},
	} {
		var z X80
		if err := z.UnmarshalText([]byte(c.text)); err != nil || z != c.want {
			t.Errorf("UnmarshalText(%q) = %s, %v; want %s", c.text, z.Internal(), err, c.want.Internal())
		}
	}

	// malformed input is an error and leaves the value unchanged
	for _, text := range []string{"", "abc", "1e", "1.2.3", " 1", "0x"} {
		z := X80One
		err := z.UnmarshalText([]byte(text))
		var numErr *strconv.NumError
		if !errors.As(err, &numErr) || !errors.Is(err, strconv.ErrSyntax) || z != X80One {
			t.Errorf("UnmarshalText(%q) = %s, %v; want a syntax error and 1", text, z.Internal(), err)
		}
	}
}

// TestUnmarshalTextEnvironment checks that decoding ignores the package-level
// rounding settings and leaves the package-level exception flags alone.
func TestUnmarshalTextEnvironment(t *testing.T) {
	withEnv(RoundUp, 32, func() {
		ClearExceptions()
		var z X80
		if err := z.UnmarshalText([]byte("0.1")); err != nil || z != (&Env{}).mustParse("0.1") {
			t.Errorf("UnmarshalText(\"0.1\") with RoundUp and precision 32 = %s, %v", z.Internal(), err)
		}
		if GetExceptions() != 0 {
			t.Errorf("UnmarshalText raised %#x in the package-level flags", GetExceptions())
		}
	})
}

func (e *Env) mustParse(s string) X80 {
	z, err := e.Parse(s)
	if err != nil {
		panic(err)
	}
	return z
}

func TestJSON(t *testing.T) {
	type record struct {
		X   X80
		Ptr *X80
		All []X80
		Map map[string]X80
	}
	third := X80One.Div(Int64ToFloatX80(3))
	in := record{
		X:   X80Pi,
		Ptr: &third,
		All: []X80{X80Zero.Neg(), X80InfNeg, X80NaN, NewFromFloat64(0.1)},
		Map: map[string]X80{"e": X80E},
	}
	data, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"X":"3.1415926535897932385","Ptr":"0.33333333333333333334",` +
		`"All":["-0","-Inf","NaN","0.10000000000000000555"],"Map":{"e":"2.7182818284590452354"}}`
	if string(data) != want {
		t.Fatalf("json.Marshal = %s\nwant %s", data, want)
	}

	var out record
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	if out.X != in.X || *out.Ptr != *in.Ptr || out.Map["e"] != X80E || len(out.All) != len(in.All) {
		t.Fatalf("json.Unmarshal = %+v, want %+v", out, in)
	}
	for i := range in.All {
		if out.All[i] != in.All[i] {
			t.Errorf("All[%d] = %s, want %s", i, out.All[i].Internal(), in.All[i].Internal())
		}
	}

	// X80 is a JSON string; a JSON number is a type error, a bad string a
	// syntax error
	var z X80
	if err := json.Unmarshal([]byte(`1.5`), &z); err == nil {
		t.Error("json.Unmarshal of a JSON number succeeded, want an error")
	}
	if err := json.Unmarshal([]byte(`"1.5x"`), &z); !errors.Is(err, strconv.ErrSyntax) {
		t.Errorf("json.Unmarshal of \"1.5x\" = %v, want a syntax error", err)
	}
}
