package etcli

import (
	"errors"
	"io"
	"strings"
)

// ErrorKind says which rule a command line broke.
type ErrorKind int

// The kinds of parse error. UnexpectedArgument is the kind etcli-zig reports
// for its fixed limits, which etcli-go does not have, so Parse never returns
// it; it keeps the kind names of the two libraries the same.
const (
	// UnknownFlag: a dash-led token names no visible flag. Sets Arg and
	// maybe Suggestion.
	UnknownFlag ErrorKind = iota
	// MissingValue: a non-bool flag is the last token with no =value. Sets
	// Flag.
	MissingValue
	// InvalidValue: a value failed its kind, its choices or its validator.
	// Sets Flag or Positional, Arg, and maybe Message and Suggestion.
	InvalidValue
	// MissingRequired: a required flag is absent. Sets Flag.
	MissingRequired
	// MissingRequiredPositional: a required positional is absent. Sets
	// Positional, the first one missing.
	MissingRequiredPositional
	// TooManyPositionals: a positional token beyond the declared ones. Sets
	// Arg.
	TooManyPositionals
	// UnknownSubcommand: a group was given a word that is not one of its
	// commands, or argv is empty. Sets CmdPath, and Arg and maybe Suggestion
	// when there was a word.
	UnknownSubcommand
	// MissingSubcommand: a group was given only flags, their values or --.
	// Sets CmdPath.
	MissingSubcommand
	// UnexpectedArgument: see the note on ErrorKind.
	UnexpectedArgument
	// DuplicateFlag: a non-list, non-count flag appeared twice under any
	// spelling. Sets Flag.
	DuplicateFlag
	// FlagGroupViolation: a flag group's rule failed. Sets Group, GroupMode,
	// GroupFlags and CmdPath.
	FlagGroupViolation
)

// String returns the stable snake_case name of the kind, such as
// unknown_flag. The names are part of the public contract.
func (k ErrorKind) String() string {
	switch k {
	case UnknownFlag:
		return "unknown_flag"
	case MissingValue:
		return "missing_value"
	case InvalidValue:
		return "invalid_value"
	case MissingRequired:
		return "missing_required"
	case MissingRequiredPositional:
		return "missing_required_positional"
	case TooManyPositionals:
		return "too_many_positionals"
	case UnknownSubcommand:
		return "unknown_subcommand"
	case MissingSubcommand:
		return "missing_subcommand"
	case UnexpectedArgument:
		return "unexpected_argument"
	case DuplicateFlag:
		return "duplicate_flag"
	case FlagGroupViolation:
		return "flag_group_violation"
	}
	return "unknown"
}

// phrase is the words an error line starts with after "error: ".
func (k ErrorKind) phrase() string {
	switch k {
	case UnknownFlag:
		return "unknown flag"
	case MissingValue:
		return "flag missing value"
	case InvalidValue:
		return "invalid value"
	case MissingRequired:
		return "required flag missing"
	case MissingRequiredPositional:
		return "required positional missing"
	case TooManyPositionals:
		return "too many positional arguments"
	case UnknownSubcommand:
		return "unknown subcommand"
	case MissingSubcommand:
		return "missing subcommand"
	case UnexpectedArgument:
		return "unexpected argument"
	case DuplicateFlag:
		return "flag specified more than once"
	case FlagGroupViolation:
		return "flag group violation"
	}
	return "error"
}

// ParseError is the error Parse returns: the kind of failure and the input
// it concerns. A field that does not apply is empty.
type ParseError struct {
	// Kind says which rule the command line broke.
	Kind ErrorKind
	// Arg is the offending argv token. It is always shown for an
	// InvalidValue, even when it is empty (--rate= gives "got ").
	Arg string
	// Flag is the long name of the flag the error concerns.
	Flag string
	// Positional is the name of the positional the error concerns.
	Positional string
	// Message is the message of a validator that rejected the value.
	Message string
	// Suggestion is the nearest known flag, command or choice.
	Suggestion string
	// CmdPath says where the error happened. For FlagGroupViolation it is the
	// full command path with the root name (tool optional); for
	// UnknownSubcommand and MissingSubcommand it is only the name of the
	// command whose children were searched, as in etcli-zig.
	CmdPath string
	// Group is the name of the flag group that failed.
	Group string
	// GroupMode is the mode of that group; it is read only when Group is set.
	GroupMode GroupMode
	// GroupFlags are the members that appeared, or every member when none
	// appeared.
	GroupFlags []string
}

// Error returns etcli-zig's error line without its leading "error: " and
// without a newline: the phrase of the kind, then each part that is set as
// [ (message)][: flag][: <positional>][: group (mode) [flags]][ (got arg)]
// [ [in: cmdpath]][; did you mean suggestion?].
func (e *ParseError) Error() string {
	var b strings.Builder
	b.WriteString(e.Kind.phrase())
	if e.Message != "" {
		b.WriteString(" (" + e.Message + ")")
	}
	if e.Flag != "" {
		b.WriteString(": " + e.Flag)
	}
	if e.Positional != "" {
		b.WriteString(": <" + e.Positional + ">")
	}
	if e.Group != "" {
		b.WriteString(": " + e.Group + " (" + e.GroupMode.String() + ")")
		if len(e.GroupFlags) > 0 {
			b.WriteString(" [" + strings.Join(e.GroupFlags, ", ") + "]")
		}
	}
	if e.Arg != "" || e.Kind == InvalidValue {
		b.WriteString(" (got " + e.Arg + ")")
	}
	if e.CmdPath != "" {
		b.WriteString(" [in: " + e.CmdPath + "]")
	}
	if e.Suggestion != "" {
		b.WriteString("; did you mean " + e.Suggestion + "?")
	}
	return b.String()
}

// FormatError writes the line etcli-zig writes for err: "error: " and the
// text of Error, then a newline. An error that is not a *ParseError is
// written the same way with its own text. It returns the writer's error.
func FormatError(w io.Writer, err error) error {
	text := ""
	if err != nil {
		text = err.Error()
	}
	var pe *ParseError
	if errors.As(err, &pe) {
		text = pe.Error()
	}
	_, werr := io.WriteString(w, "error: "+text+"\n")
	return werr
}
