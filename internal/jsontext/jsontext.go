// Package jsontext writes JSON strings byte for byte as ledger files already
// hold them: the short escapes, lowercase hexadecimal, and no HTML escaping.
package jsontext

import (
	"strconv"
	"unicode/utf16"
	"unicode/utf8"
)

// AppendString appends s to dst as a JSON string. With asciiOnly, DEL and
// every character outside ASCII is written as \uxxxx. A string that is not
// valid UTF-8 is written as an array of its bytes.
func AppendString(dst []byte, s string, asciiOnly bool) []byte {
	if !utf8.ValidString(s) {
		dst = append(dst, '[')
		for i := range len(s) {
			if i > 0 {
				dst = append(dst, ',')
			}
			dst = strconv.AppendUint(dst, uint64(s[i]), 10)
		}
		return append(dst, ']')
	}
	dst = append(dst, '"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			dst = append(dst, '\\', byte(r))
		case r == '\b':
			dst = append(dst, '\\', 'b')
		case r == '\f':
			dst = append(dst, '\\', 'f')
		case r == '\n':
			dst = append(dst, '\\', 'n')
		case r == '\r':
			dst = append(dst, '\\', 'r')
		case r == '\t':
			dst = append(dst, '\\', 't')
		case r < 0x20, asciiOnly && r >= 0x7f:
			if r > 0xffff {
				high, low := utf16.EncodeRune(r)
				dst = appendUnit(appendUnit(dst, high), low)
			} else {
				dst = appendUnit(dst, r)
			}
		default:
			dst = utf8.AppendRune(dst, r)
		}
	}
	return append(dst, '"')
}

func appendUnit(dst []byte, r rune) []byte {
	const digits = "0123456789abcdef"
	return append(dst, '\\', 'u', digits[r>>12&15], digits[r>>8&15], digits[r>>4&15], digits[r&15])
}
