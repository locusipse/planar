package ledger

import (
	"math"
	"strconv"

	"github.com/locusipse/planar/internal/jsontext"
)

// The members of a received document are converted as its readers always have:
// a string may be an array of its bytes, and an integer may be written as a
// string or a number without a fraction.

func typedString(v jsontext.Value) (string, error) {
	switch v.Kind {
	case jsontext.String:
		return v.Text, nil
	case jsontext.Array:
		b := make([]byte, len(v.Items))
		for i, item := range v.Items {
			n, err := typedInt(item)
			if err != nil {
				return "", err
			}
			if n < 0 || n > 255 {
				return "", ErrOverflow
			}
			b[i] = byte(n)
		}
		return string(b), nil
	}
	return "", ErrUnexpectedToken
}

func typedInt(v jsontext.Value) (int64, error) {
	switch v.Kind {
	case jsontext.Int:
		return v.Int, nil
	case jsontext.String, jsontext.Number:
		if n, err := strconv.ParseInt(v.Text, 10, 64); err == nil {
			return n, nil
		} else if v.Kind == jsontext.String {
			if numeric := err.(*strconv.NumError); numeric.Err == strconv.ErrRange {
				return 0, ErrOverflow
			}
			return 0, errInvalidCharacter
		}
		f, err := strconv.ParseFloat(v.Text, 64)
		switch {
		case err != nil || f >= math.MaxInt64 || f < math.MinInt64:
			return 0, ErrOverflow
		case f != math.Trunc(f):
			return 0, errInvalidNumber
		}
		return int64(f), nil
	}
	return 0, ErrUnexpectedToken
}

// field converts one member of an object.
type field struct {
	name     string
	optional bool
	decode   func(jsontext.Value) error
}

// object converts the members of v in document order, ignoring unknown ones,
// and requires every one that is not optional.
func object(v jsontext.Value, fields ...field) error {
	if v.Kind != jsontext.Object {
		return ErrUnexpectedToken
	}
	seen := map[string]bool{}
	for _, member := range v.Members {
		for _, f := range fields {
			if f.name != member.Key {
				continue
			}
			seen[f.name] = true
			if err := f.decode(member.Value); err != nil {
				return err
			}
		}
	}
	for _, f := range fields {
		if !f.optional && !seen[f.name] {
			return ErrMissingField
		}
	}
	return nil
}

func into(name string, out *string) field {
	return field{name: name, decode: func(v jsontext.Value) (err error) {
		*out, err = typedString(v)
		return err
	}}
}

func intoInt(name string, out *int64) field {
	return field{name: name, decode: func(v jsontext.Value) (err error) {
		*out, err = typedInt(v)
		return err
	}}
}

// orNull reads a string or null into out.
func orNull(name string, out **string) field {
	return field{name: name, decode: func(v jsontext.Value) error {
		if v.Kind == jsontext.Null {
			return nil
		}
		s, err := typedString(v)
		*out = &s
		return err
	}}
}

func list[T any](name string, out *[]T, one func(jsontext.Value, *T) error) field {
	return field{name: name, decode: func(v jsontext.Value) error {
		if v.Kind != jsontext.Array {
			return ErrUnexpectedToken
		}
		*out = make([]T, len(v.Items))
		for i, item := range v.Items {
			if err := one(item, &(*out)[i]); err != nil {
				return err
			}
		}
		return nil
	}}
}

// stringList checks that text is a JSON array of strings.
func stringList(text string) error {
	v, err := jsontext.Parse([]byte(text))
	if err != nil {
		return err
	}
	if v.Kind != jsontext.Array {
		return ErrUnexpectedToken
	}
	for _, item := range v.Items {
		if _, err := typedString(item); err != nil {
			return err
		}
	}
	return nil
}
