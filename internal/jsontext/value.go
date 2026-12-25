package jsontext

import (
	"errors"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Kind is the type of a Value.
type Kind int

// The kinds of value. A Number is one that is not an int64: it keeps its text.
const (
	Null Kind = iota
	Bool
	Int
	Number
	String
	Array
	Object
)

// Value is a parsed JSON value. An object keeps the order of its members.
type Value struct {
	Kind    Kind
	Bool    bool
	Int     int64
	Text    string // of a String, or the digits of a Number
	Items   []Value
	Members []Member
	// Repeated names the keys ParseLoose found more than once.
	Repeated []string
}

// Member is one key of an object and its value.
type Member struct {
	Key   string
	Value Value
}

// Get returns the value of key in an object, or nil.
func (v *Value) Get(key string) *Value {
	for i := range v.Members {
		if v.Members[i].Key == key {
			return &v.Members[i].Value
		}
	}
	return nil
}

// Set replaces the value of key in an object, or adds it at the end.
func (v *Value) Set(key string, value Value) {
	if found := v.Get(key); found != nil {
		*found = value
		return
	}
	v.Members = append(v.Members, Member{key, value})
}

// NewString, NewInt, NewBool, NewArray and NewObject build values.
func NewString(s string) Value          { return Value{Kind: String, Text: s} }
func NewInt(i int64) Value              { return Value{Kind: Int, Int: i} }
func NewBool(b bool) Value              { return Value{Kind: Bool, Bool: b} }
func NewArray(items ...Value) Value     { return Value{Kind: Array, Items: items} }
func NewObject(members ...Member) Value { return Value{Kind: Object, Members: members} }

// The ways a document fails to parse.
var (
	ErrSyntax    = errors.New("SyntaxError")
	ErrEnd       = errors.New("UnexpectedEndOfInput")
	ErrDuplicate = errors.New("DuplicateField")
)

// Parse reads one JSON document. A key repeated in an object is ErrDuplicate.
func Parse(data []byte) (Value, error) { return parse(data, false) }

// ParseLoose is Parse for a reader that ignores unknown keys: the first of a
// repeated key is kept and the key is listed in Repeated.
func ParseLoose(data []byte) (Value, error) { return parse(data, true) }

type parser struct {
	data  []byte
	at    int
	loose bool
}

func parse(data []byte, loose bool) (Value, error) {
	p := &parser{data: data, loose: loose}
	v, err := p.value()
	if err != nil {
		return Value{}, err
	}
	p.space()
	if p.at != len(p.data) {
		return Value{}, ErrSyntax
	}
	return v, nil
}

func (p *parser) space() {
	for p.at < len(p.data) && strings.IndexByte(" \t\r\n", p.data[p.at]) >= 0 {
		p.at++
	}
}

// peek skips space and returns the next byte.
func (p *parser) peek() (byte, error) {
	p.space()
	if p.at >= len(p.data) {
		return 0, ErrEnd
	}
	return p.data[p.at], nil
}

func (p *parser) value() (Value, error) {
	c, err := p.peek()
	if err != nil {
		return Value{}, err
	}
	switch {
	case c == '{':
		return p.object()
	case c == '[':
		return p.array()
	case c == '"':
		s, err := p.str()
		return NewString(s), err
	case c == 't':
		return NewBool(true), p.word("true")
	case c == 'f':
		return NewBool(false), p.word("false")
	case c == 'n':
		return Value{}, p.word("null")
	case c == '-' || (c >= '0' && c <= '9'):
		return p.number()
	}
	return Value{}, ErrSyntax
}

func (p *parser) word(word string) error {
	for i := range len(word) {
		if p.at >= len(p.data) {
			return ErrEnd
		}
		if p.data[p.at] != word[i] {
			return ErrSyntax
		}
		p.at++
	}
	return nil
}

func (p *parser) digits() error {
	if p.at >= len(p.data) {
		return ErrEnd
	}
	start := p.at
	for p.at < len(p.data) && p.data[p.at] >= '0' && p.data[p.at] <= '9' {
		p.at++
	}
	if p.at == start {
		return ErrSyntax
	}
	return nil
}

func (p *parser) number() (Value, error) {
	start := p.at
	if p.data[p.at] == '-' {
		p.at++
	}
	if p.at < len(p.data) && p.data[p.at] == '0' {
		p.at++
	} else if err := p.digits(); err != nil {
		return Value{}, err
	}
	whole := true
	if p.at < len(p.data) && p.data[p.at] == '.' {
		p.at++
		whole = false
		if err := p.digits(); err != nil {
			return Value{}, err
		}
	}
	if p.at < len(p.data) && (p.data[p.at] == 'e' || p.data[p.at] == 'E') {
		p.at++
		whole = false
		if p.at < len(p.data) && (p.data[p.at] == '+' || p.data[p.at] == '-') {
			p.at++
		}
		if err := p.digits(); err != nil {
			return Value{}, err
		}
	}
	text := string(p.data[start:p.at])
	if whole && text != "-0" {
		if n, err := strconv.ParseInt(text, 10, 64); err == nil {
			return NewInt(n), nil
		}
	}
	return Value{Kind: Number, Text: text}, nil
}

func (p *parser) hex4() (rune, error) {
	if p.at+4 > len(p.data) {
		return 0, ErrEnd
	}
	n, err := strconv.ParseUint(string(p.data[p.at:p.at+4]), 16, 16)
	if err != nil {
		return 0, ErrSyntax
	}
	p.at += 4
	return rune(n), nil
}

func (p *parser) str() (string, error) {
	p.at++
	var b []byte
	for {
		if p.at >= len(p.data) {
			return "", ErrEnd
		}
		c := p.data[p.at]
		switch {
		case c == '"':
			p.at++
			if !utf8.Valid(b) {
				return "", ErrSyntax
			}
			return string(b), nil
		case c < 0x20:
			return "", ErrSyntax
		case c != '\\':
			b = append(b, c)
			p.at++
			continue
		}
		if p.at+1 >= len(p.data) {
			return "", ErrEnd
		}
		escape := p.data[p.at+1]
		p.at += 2
		if at := strings.IndexByte(`"\/bfnrt`, escape); at >= 0 {
			b = append(b, "\"\\/\b\f\n\r\t"[at])
			continue
		}
		if escape != 'u' {
			return "", ErrSyntax
		}
		r, err := p.hex4()
		if err != nil {
			return "", err
		}
		if utf16.IsSurrogate(r) {
			if r >= 0xdc00 || p.at+2 > len(p.data) || string(p.data[p.at:p.at+2]) != `\u` {
				return "", ErrSyntax
			}
			p.at += 2
			low, err := p.hex4()
			if err != nil {
				return "", err
			}
			if r = utf16.DecodeRune(r, low); r == utf8.RuneError {
				return "", ErrSyntax
			}
		}
		b = utf8.AppendRune(b, r)
	}
}

// next consumes a separator or the closing byte, and reports the latter.
func (p *parser) next(closing byte) (bool, error) {
	c, err := p.peek()
	if err != nil {
		return false, err
	}
	p.at++
	switch c {
	case closing:
		return true, nil
	case ',':
		return false, nil
	}
	return false, ErrSyntax
}

func (p *parser) array() (Value, error) {
	p.at++
	v := Value{Kind: Array}
	c, err := p.peek()
	if err != nil {
		return v, err
	}
	if c == ']' {
		p.at++
		return v, nil
	}
	for {
		item, err := p.value()
		if err != nil {
			return v, err
		}
		v.Items = append(v.Items, item)
		if done, err := p.next(']'); done || err != nil {
			return v, err
		}
	}
}

func (p *parser) object() (Value, error) {
	p.at++
	v := Value{Kind: Object}
	c, err := p.peek()
	if err != nil {
		return v, err
	}
	if c == '}' {
		p.at++
		return v, nil
	}
	seen := map[string]bool{}
	for {
		c, err := p.peek()
		if err != nil {
			return v, err
		}
		if c != '"' {
			return v, ErrSyntax
		}
		key, err := p.str()
		if err != nil {
			return v, err
		}
		if seen[key] && !p.loose {
			return v, ErrDuplicate
		}
		if c, err = p.peek(); err != nil {
			return v, err
		}
		if c != ':' {
			return v, ErrSyntax
		}
		p.at++
		value, err := p.value()
		if err != nil {
			return v, err
		}
		if seen[key] {
			v.Repeated = append(v.Repeated, key)
		} else {
			seen[key] = true
			v.Members = append(v.Members, Member{key, value})
		}
		if done, err := p.next('}'); done || err != nil {
			return v, err
		}
	}
}

// Append appends v on one line, without spaces.
func Append(dst []byte, v Value) []byte { return appendValue(dst, v, -1) }

// AppendIndented appends v over several lines, indented by two spaces.
func AppendIndented(dst []byte, v Value) []byte { return appendValue(dst, v, 0) }

// appendValue writes v at an indentation depth; a negative depth is one line.
func appendValue(dst []byte, v Value, depth int) []byte {
	line := func(d int) {
		if depth >= 0 {
			dst = append(append(dst, '\n'), strings.Repeat("  ", d)...)
		}
	}
	child := -1
	if depth >= 0 {
		child = depth + 1
	}
	switch v.Kind {
	case Null:
		return append(dst, "null"...)
	case Bool:
		return strconv.AppendBool(dst, v.Bool)
	case Int:
		return strconv.AppendInt(dst, v.Int, 10)
	case Number:
		return append(dst, v.Text...)
	case String:
		return AppendString(dst, v.Text, false)
	case Array:
		dst = append(dst, '[')
		for i, item := range v.Items {
			if i > 0 {
				dst = append(dst, ',')
			}
			line(depth + 1)
			dst = appendValue(dst, item, child)
		}
		if len(v.Items) > 0 {
			line(depth)
		}
		return append(dst, ']')
	}
	dst = append(dst, '{')
	for i, member := range v.Members {
		if i > 0 {
			dst = append(dst, ',')
		}
		line(depth + 1)
		dst = append(AppendString(dst, member.Key, false), ':')
		if depth >= 0 {
			dst = append(dst, ' ')
		}
		dst = appendValue(dst, member.Value, child)
	}
	if len(v.Members) > 0 {
		line(depth)
	}
	return append(dst, '}')
}
