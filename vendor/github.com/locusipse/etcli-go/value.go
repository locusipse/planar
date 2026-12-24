package etcli

import (
	"errors"
	"math"
	"strconv"
	"strings"
	"time"
)

var errInvalidValue = errors.New("invalid value")

// parseDuration reads etcli-zig's duration syntax ("The duration helper" in
// https://github.com/locusipse/etcli-zig/blob/main/docs/guides/flags-and-arguments.md):
// one or more ASCII digits, optional spaces or tabs, an optional unit ns, us,
// ms, s, m or h, and optional spaces or tabs. A number with no unit is
// seconds. Units are case-sensitive. Fractions, signs, compound values such
// as 1h30m and a value that does not fit a time.Duration are invalid.
func parseDuration(text string) (time.Duration, error) {
	end := 0
	for end < len(text) && text[end] >= '0' && text[end] <= '9' {
		end++
	}
	if end == 0 {
		return 0, errInvalidValue
	}
	num, err := strconv.ParseUint(text[:end], 10, 64)
	if err != nil {
		return 0, errInvalidValue
	}
	unit := strings.Trim(text[end:], " \t")
	scale, ok := durationUnits[unit]
	if !ok {
		return 0, errInvalidValue
	}
	if num > uint64(math.MaxInt64)/scale {
		return 0, errInvalidValue
	}
	return time.Duration(num * scale), nil
}

// durationUnits maps a unit to its nanoseconds; the bare number is seconds.
var durationUnits = map[string]uint64{
	"":   uint64(time.Second),
	"ns": uint64(time.Nanosecond),
	"us": uint64(time.Microsecond),
	"ms": uint64(time.Millisecond),
	"s":  uint64(time.Second),
	"m":  uint64(time.Minute),
	"h":  uint64(time.Hour),
}

// formatDuration writes d in the largest unit that divides it evenly, as
// etcli-zig does: 10m, 1500ms, 0s. A negative duration is not a
// valid default; it is written in nanoseconds.
func formatDuration(d time.Duration) string {
	if d == 0 {
		return "0s"
	}
	if d < 0 {
		return strconv.FormatInt(int64(d), 10) + "ns"
	}
	for _, u := range []struct {
		name string
		size time.Duration
	}{
		{"h", time.Hour},
		{"m", time.Minute},
		{"s", time.Second},
		{"ms", time.Millisecond},
		{"us", time.Microsecond},
	} {
		if d%u.size == 0 {
			return strconv.FormatInt(int64(d/u.size), 10) + u.name
		}
	}
	return strconv.FormatInt(int64(d), 10) + "ns"
}

// parseBool reads exactly true or false.
func parseBool(text string) (bool, bool) {
	switch text {
	case "true":
		return true, true
	case "false":
		return false, true
	}
	return false, false
}

// convert reads text as a value of the kind and returns it as the kind's Go
// type (bool, string, int64, float64, time.Duration). Choice values are
// checked by the caller and kept as text.
func convert(kind Kind, text string) (any, bool) {
	switch kind {
	case Bool:
		return parseBool(text)
	case Int:
		v, err := strconv.ParseInt(text, 10, 64)
		return v, err == nil
	case Float:
		v, err := strconv.ParseFloat(text, 64)
		return v, err == nil
	case Duration:
		v, err := parseDuration(text)
		return v, err == nil
	}
	return text, true
}
