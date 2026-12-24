package etcli

// Kind is the kind of value a flag or positional takes. The zero value is
// String.
type Kind int

// The kinds of value. Bool is a flag set by presence or a positional that
// reads true or false; Choice is one of a flag's Choices and is for flags
// only; Duration reads etcli-zig's syntax (500ms, 10m, a bare number of
// seconds).
const (
	String Kind = iota
	Bool
	Int
	Float
	Duration
	Path
	Choice
)

// String returns the name help shows for the kind: bool, string, int, float,
// duration, path or choice.
func (k Kind) String() string {
	switch k {
	case String:
		return "string"
	case Bool:
		return "bool"
	case Int:
		return "int"
	case Float:
		return "float"
	case Duration:
		return "duration"
	case Path:
		return "path"
	case Choice:
		return "choice"
	}
	return "unknown"
}

// GroupMode is the rule a FlagGroup enforces over its member flags.
type GroupMode int

// The group modes. MutuallyExclusive fails when two or more members appear,
// RequiredOne when none appears, RequiredExactlyOne when the number that
// appear is not one.
const (
	MutuallyExclusive GroupMode = iota
	RequiredOne
	RequiredExactlyOne
)

// String returns the stable snake_case name error lines use:
// mutually_exclusive, required_one or required_exactly_one.
func (m GroupMode) String() string {
	switch m {
	case MutuallyExclusive:
		return "mutually_exclusive"
	case RequiredOne:
		return "required_one"
	case RequiredExactlyOne:
		return "required_exactly_one"
	}
	return "unknown"
}

// label is the text help shows for the mode.
func (m GroupMode) label() string {
	switch m {
	case MutuallyExclusive:
		return "mutually exclusive"
	case RequiredOne:
		return "at least one required"
	case RequiredExactlyOne:
		return "exactly one required"
	}
	return "unknown"
}

// Deprecation marks a command or flag deprecated. It keeps working; help
// shows the note and Run warns on stderr. A deprecation needs a Message or a
// Replacement.
type Deprecation struct {
	// Message is free-form reason or advice.
	Message string
	// Replacement is what to use instead, such as --output.
	Replacement string
}

// Cmd is one node of the command tree. The root is the program: its Name is
// the program name. A non-root command is a leaf when it has a handler or no
// children, and a group otherwise; only leaves are matched by Parse, and the
// root never is.
//
// A zero value means the field is absent.
type Cmd struct {
	// Name is the canonical name, matched exactly in argv and used in paths.
	Name string
	// Aliases are other spellings that match the same command.
	Aliases []string
	// Hidden omits the command from help unless HelpOptions.IncludeHidden is
	// set. It still parses.
	Hidden bool
	// Deprecated marks the command deprecated; Run warns when it is invoked.
	Deprecated *Deprecation
	// Desc is the one-line summary in the parent's command list, and the
	// lead-in of the command's own help when LongDesc is empty.
	Desc string
	// LongDesc is the lead-in of the command's own help page, printed
	// verbatim.
	LongDesc string
	// Flags are declared on this command and visible here and at every
	// descendant.
	Flags []Flag
	// Positionals are filled in declaration order.
	Positionals []Positional
	// FlagGroups state relationships between visible flags. Only the matched
	// leaf's own groups are enforced.
	FlagGroups []FlagGroup
	// AllowUnknownFlags skips an unknown flag, and the next token when it
	// does not start with a dash, instead of failing.
	AllowUnknownFlags bool
	// AllowExtraPositionals ignores positional tokens beyond the declared
	// ones instead of failing.
	AllowExtraPositionals bool
	// Rest names the field of a handler's struct that collects the extra
	// positional tokens, in exported form. It implies AllowExtraPositionals.
	Rest string
	// Cmds are the children.
	Cmds []Cmd
	// Run is the command's handler, made with Handle.
	Run Handler
}

// Flag is a named option, written --long, -s or an alias.
type Flag struct {
	// Long is the canonical name with its leading --, such as --dry-run.
	Long string
	// Aliases are other long names, each with --.
	Aliases []string
	// Short is one ASCII letter or digit, written -c. h is reserved.
	Short rune
	// Hidden omits the flag from help unless requested. It still parses.
	Hidden bool
	// Deprecated marks the flag deprecated; Run warns when it is used.
	Deprecated *Deprecation
	// Desc is the description help shows.
	Desc string
	// Kind is the kind of value; String by default.
	Kind Kind
	// List makes the flag repeatable; its field is a []string.
	List bool
	// Count makes the flag count its occurrences (-vvv); it takes no value,
	// has kind Bool, and its field is an int.
	Count bool
	// ValueName is the placeholder for the value, such as PATH. It does not
	// change parsing.
	ValueName string
	// Choices are the allowed values of a Choice flag.
	Choices []string
	// Default is the value when the flag is absent, of the kind's Go type:
	// bool, string, int64, float64, time.Duration, string for a path and
	// string for a choice.
	Default any
	// Required makes the flag necessary, in argv or, under Run, in the
	// environment.
	Required bool
	// Env names an environment variable Run reads as a fallback.
	Env string
	// Validator receives the raw text before the kind conversion. It returns
	// "" to accept and a message to reject.
	Validator func(string) string
}

// Positional is a value identified by its position after the command path.
// The zero value of Optional makes it required, as in etcli-zig.
type Positional struct {
	// Name is shown as <name> in help.
	Name string
	// Desc is the description help shows.
	Desc string
	// Kind is the kind of value; never Choice.
	Kind Kind
	// Optional makes the positional optional; its field is then a pointer, or
	// holds Default when one is declared.
	Optional bool
	// Default is the value when an optional positional is omitted, of the
	// kind's Go type.
	Default any
	// Validator receives the raw token before the kind conversion. It returns
	// "" to accept and a message to reject.
	Validator func(string) string

	// values are the words a completion script offers for the positional.
	// Only the completion built-in sets it: the tree has no completion hints.
	values []string
}

// FlagGroup states a rule about several flags of one command.
type FlagGroup struct {
	// Name is unique within the command and shown in help and errors.
	Name string
	// Mode is the rule the group enforces.
	Mode GroupMode
	// Flags are the canonical long names of the member flags.
	Flags []string
	// Desc is the description help shows.
	Desc string
}
