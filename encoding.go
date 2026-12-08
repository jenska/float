package float

// AppendText implements encoding.TextAppender: it appends a.String(), the
// shortest decimal that UnmarshalText reads back as the same value, to b.
// Infinities are written as "+Inf" and "-Inf" and NaNs as "NaN", without
// their sign and payload; use Bytes to keep those.
func (a X80) AppendText(b []byte) ([]byte, error) {
	return a.Append(b, 'g', -1), nil
}

// MarshalText implements encoding.TextMarshaler, so that X80 values are
// encoded as JSON strings such as "0.1", which keep every bit of finite
// values and can hold infinities and NaNs. The text is a.String(); see
// AppendText.
func (a X80) MarshalText() ([]byte, error) {
	return a.AppendText(make([]byte, 0, 32))
}

// UnmarshalText implements encoding.TextUnmarshaler: it sets a to the value
// of text, which has any form that Parse accepts.  Unlike Parse, it always
// rounds to nearest even at full precision and raises no exceptions, so that
// decoding does not depend on the package-level settings.  It returns the
// error of Parse if text is malformed, and leaves a unchanged then.
func (a *X80) UnmarshalText(text []byte) error {
	z, err := (&Env{}).Parse(string(text))
	if err != nil {
		return err
	}
	*a = z
	return nil
}
