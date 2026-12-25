package etcli

// Result is what Parse returns on success.
type Result struct {
	// Path holds the canonical names of the commands from below the root to
	// the matched leaf, or to the command whose help was asked for. It is
	// empty for the root.
	Path []string
	// Help is true for a help request: --help or -h, or a group named with
	// nothing after it. Args is then nil.
	Help bool
	// Args points to the matched leaf's handler struct, filled from the
	// command line, when the leaf has a handler; it is nil otherwise.
	Args any
	// DeprecatedFlags are the canonical long names of the deprecated flags
	// this parse matched, each once, in first-use order.
	DeprecatedFlags []string
}

// parsed is a Result with what Run needs besides.
type parsed struct {
	Result
	leaf  *Cmd   // the matched leaf, or the command whose help was asked for
	flags []Flag // the flags visible at the leaf: inherited, then its own
}

// Parse reads argv against the tree. argv[0] is the program name and is
// ignored. It follows etcli-zig's parsing rules: it
// resolves the command path, then reads the rest of the tokens against the
// matched leaf's flags and positionals. On failure the error is a
// *ParseError. Parse writes nothing, reads no environment and keeps no state
// between calls.
func Parse(root Cmd, argv []string) (Result, error) {
	p, err := parse(&root, argv)
	if err != nil {
		return Result{}, err
	}
	return p.Result, nil
}

// parse is Parse with the matched command; the error is a *ParseError, and a
// nil one is a nil error.
func parse(root *Cmd, argv []string) (*parsed, error) {
	p, perr := parseArgv(root, argv)
	if perr != nil {
		return nil, perr
	}
	return p, nil
}

func parseArgv(root *Cmd, argv []string) (*parsed, *ParseError) {
	if len(argv) == 0 {
		return nil, &ParseError{Kind: UnknownSubcommand, CmdPath: root.Name}
	}

	// Resolution: every token that names a child of the current command moves
	// the path to that child; every other token goes to the tail.
	scope := []*Cmd{root}
	current := root
	var tail []string
	firstWord, hasWord := "", false
	passthrough := false
	for i := 1; i < len(argv); i++ {
		tok := argv[i]
		if tok == "" {
			continue
		}
		if passthrough || tok[0] != '-' || tok == "-" {
			if !passthrough {
				if child := findChild(current, tok); child != nil {
					scope = append(scope, child)
					current = child
					continue
				}
			}
			tail = append(tail, tok)
			if !hasWord {
				firstWord, hasWord = tok, true
			}
			continue
		}
		if tok == "--" {
			tail = append(tail, tok)
			passthrough = true
			continue
		}
		tail = append(tail, tok)
		// A non-bool flag of the commands on the path takes the next token
		// as its value, so that token is never read as a command.
		if flagWantsValue(scope, tok) {
			i++
			if i < len(argv) {
				tail = append(tail, argv[i])
			}
		}
	}

	path := make([]string, 0, len(scope)-1)
	for _, c := range scope[1:] {
		path = append(path, c.Name)
	}

	// Help is global: --help or -h before -- wins over every other check.
	for _, t := range tail {
		if t == "--" {
			break
		}
		if t == "--help" || t == "-h" {
			return &parsed{Result: Result{Path: path, Help: true}, leaf: current}, nil
		}
	}

	if current != root && (current.Run.isSet() || len(current.Cmds) == 0) {
		return parseLeaf(scope, path, tail)
	}

	// The path names a group, or the root.
	if len(tail) == 0 && len(current.Cmds) > 0 {
		return &parsed{Result: Result{Path: path, Help: true}, leaf: current}, nil
	}
	if !hasWord && len(tail) > 0 {
		return nil, &ParseError{Kind: MissingSubcommand, CmdPath: current.Name}
	}
	return nil, &ParseError{
		Kind:       UnknownSubcommand,
		Arg:        firstWord,
		CmdPath:    current.Name,
		Suggestion: suggestWord(current, firstWord, hasWord),
	}
}

func suggestWord(cmd *Cmd, word string, has bool) string {
	if !has {
		return ""
	}
	return suggestCommand(cmd, word)
}

// findChild returns the child of cmd that tok names or aliases.
func findChild(cmd *Cmd, tok string) *Cmd {
	for i := range cmd.Cmds {
		c := &cmd.Cmds[i]
		if c.Name == tok {
			return c
		}
		for _, alias := range c.Aliases {
			if alias == tok {
				return c
			}
		}
	}
	return nil
}

// flagWantsValue reports whether tok is exactly a flag, long or short, of one
// of the commands in scope that takes a separate value.
func flagWantsValue(scope []*Cmd, tok string) bool {
	if len(tok) >= 2 && tok[0] == '-' && tok[1] == '-' {
		for _, node := range scope {
			for i := range node.Flags {
				if f := &node.Flags[i]; flagLongMatches(f, tok) {
					return f.Kind != Bool
				}
			}
		}
		return false
	}
	if len(tok) == 2 && tok[0] == '-' {
		for _, node := range scope {
			for i := range node.Flags {
				if f := &node.Flags[i]; f.Short != 0 && f.Short == rune(tok[1]) {
					return f.Kind != Bool
				}
			}
		}
	}
	return false
}

func flagLongMatches(f *Flag, tok string) bool {
	if f.Long == tok {
		return true
	}
	for _, alias := range f.Aliases {
		if alias == tok {
			return true
		}
	}
	return false
}

// flagNegationMatches reports whether tok is --no-<name> for the long name or
// an alias of f.
func flagNegationMatches(f *Flag, tok string) bool {
	for _, name := range append([]string{f.Long}, f.Aliases...) {
		if len(name) >= 2 && name[:2] == "--" && "--no-"+name[2:] == tok {
			return true
		}
	}
	return false
}

// leafParser holds the state of reading the tail against one leaf.
type leafParser struct {
	leaf       *Cmd
	flags      []Flag
	seen       []bool
	vals       values
	deprecated []string
	filled     int // positionals filled so far
}

// parseLeaf reads the tail against the leaf at the end of scope.
func parseLeaf(scope []*Cmd, path []string, tail []string) (*parsed, *ParseError) {
	leaf := scope[len(scope)-1]
	var flags []Flag
	for _, node := range scope {
		flags = append(flags, node.Flags...)
	}
	lp := &leafParser{
		leaf:  leaf,
		flags: flags,
		seen:  make([]bool, len(flags)),
		vals: values{
			flags:      make([]flagValue, len(flags)),
			positional: make([]any, len(leaf.Positionals)),
		},
	}
	if err := lp.read(tail); err != nil {
		return nil, err
	}
	if err := lp.checkRequired(scope); err != nil {
		return nil, err
	}
	res := Result{Path: path, DeprecatedFlags: lp.deprecated}
	if leaf.Run.isSet() {
		res.Args = newArgs(leaf.Run, flags, leaf, &lp.vals)
	}
	return &parsed{Result: res, leaf: leaf, flags: flags}, nil
}

func (lp *leafParser) record(f *Flag) {
	if f.Deprecated == nil {
		return
	}
	for _, long := range lp.deprecated {
		if long == f.Long {
			return
		}
	}
	lp.deprecated = append(lp.deprecated, f.Long)
}

// read reads the tail left to right: flags, then positionals, reporting the
// first error found.
func (lp *leafParser) read(tail []string) *ParseError {
	leaf := lp.leaf
	allowExtra := leaf.AllowExtraPositionals || leaf.Rest != ""
	filled := 0
	doubleDash := false
	for i := 0; i < len(tail); i++ {
		tok := tail[i]
		if tok == "" {
			continue
		}
		if !doubleDash && tok == "--" {
			doubleDash = true
			continue
		}
		// -5 is a positional, not a flag, when the next positional is an int.
		negativeNumber := !doubleDash && looksLikeNegativeNumber(tok) &&
			filled < len(leaf.Positionals) && leaf.Positionals[filled].Kind == Int

		if !doubleDash && len(tok) >= 2 && tok[0] == '-' && !negativeNumber {
			if len(tok) > 2 && tok[1] != '-' {
				done, err := lp.shortExpansion(tok)
				if err != nil {
					return err
				}
				if done {
					continue
				}
			}
			m, ok := lp.matchFlag(tok)
			if !ok {
				if leaf.AllowUnknownFlags {
					// Skip the flag, and the next token when it does not
					// start with a dash.
					if i+1 < len(tail) {
						if next := tail[i+1]; next == "" || next[0] != '-' {
							i++
						}
					}
					continue
				}
				return &ParseError{Kind: UnknownFlag, Arg: tok, Suggestion: suggestFlag(lp.flags, tok)}
			}
			f := &lp.flags[m.index]
			if !f.List && !f.Count && lp.seen[m.index] {
				return &ParseError{Kind: DuplicateFlag, Flag: f.Long}
			}
			lp.seen[m.index] = true
			lp.record(f)
			if f.Count {
				lp.vals.flags[m.index].count++
				continue
			}
			if f.Kind == Bool {
				value := true
				switch {
				case m.negated:
					value = false
				case m.hasInline:
					v, ok := parseBool(m.inline)
					if !ok {
						return &ParseError{Kind: InvalidValue, Flag: f.Long, Arg: m.inline}
					}
					value = v
				}
				lp.vals.flags[m.index].set = true
				lp.vals.flags[m.index].value = value
				continue
			}
			raw := m.inline
			if !m.hasInline {
				i++
				if i >= len(tail) {
					return &ParseError{Kind: MissingValue, Flag: f.Long}
				}
				raw = tail[i]
			}
			if err := lp.store(m.index, raw); err != nil {
				return err
			}
			continue
		}

		// A positional.
		if filled >= len(leaf.Positionals) {
			if allowExtra {
				if leaf.Rest != "" {
					lp.vals.rest = append(lp.vals.rest, tok)
				}
				continue
			}
			return &ParseError{Kind: TooManyPositionals, Arg: tok}
		}
		p := &leaf.Positionals[filled]
		if p.Validator != nil {
			if msg := p.Validator(tok); msg != "" {
				return &ParseError{Kind: InvalidValue, Positional: p.Name, Arg: tok, Message: msg}
			}
		}
		v, ok := convert(p.Kind, tok)
		if !ok {
			return &ParseError{Kind: InvalidValue, Positional: p.Name, Arg: tok}
		}
		lp.vals.positional[filled] = v
		filled++
	}

	lp.filled = filled
	return nil
}

// flagMatch is a flag a token names.
type flagMatch struct {
	index     int
	inline    string // the text after = in --flag=value
	hasInline bool
	negated   bool // --no-flag
}

// matchFlag finds the flag a token names, long or short, or says it names
// none. The flags are tried in order, and for each its long name or alias,
// then its negation, then name=value.
func (lp *leafParser) matchFlag(tok string) (flagMatch, bool) {
	if len(tok) >= 2 && tok[0] == '-' && tok[1] == '-' {
		for i := range lp.flags {
			f := &lp.flags[i]
			if flagLongMatches(f, tok) {
				return flagMatch{index: i}, true
			}
			if f.Kind == Bool && !f.Count && flagNegationMatches(f, tok) {
				return flagMatch{index: i, negated: true}, true
			}
			for _, name := range append([]string{f.Long}, f.Aliases...) {
				if len(tok) > len(name) && tok[:len(name)] == name && tok[len(name)] == '=' {
					return flagMatch{index: i, inline: tok[len(name)+1:], hasInline: true}, true
				}
			}
		}
		return flagMatch{}, false
	}
	if len(tok) == 2 && tok[0] == '-' {
		if i := lp.shortIndex(tok[1]); i >= 0 {
			return flagMatch{index: i}, true
		}
	}
	return flagMatch{}, false
}

// shortIndex returns the index of the flag whose short form is c, or -1.
func (lp *leafParser) shortIndex(c byte) int {
	for i := range lp.flags {
		if s := lp.flags[i].Short; s != 0 && s == rune(c) {
			return i
		}
	}
	return -1
}

// shortExpansion reads a token such as -xvalue or -abc. When the first
// character is a non-bool flag the rest is its value; otherwise every
// character must be a bool or count flag. It reports false, having read
// nothing, when the token is neither, so that it fails as an unknown flag.
func (lp *leafParser) shortExpansion(tok string) (bool, *ParseError) {
	first := lp.shortIndex(tok[1])
	if first < 0 {
		return false, nil
	}
	f := &lp.flags[first]
	if f.Kind != Bool {
		if !f.List && lp.seen[first] {
			return false, &ParseError{Kind: DuplicateFlag, Flag: f.Long}
		}
		lp.seen[first] = true
		lp.record(f)
		if err := lp.store(first, tok[2:]); err != nil {
			return false, err
		}
		return true, nil
	}
	for pos := 1; pos < len(tok); pos++ {
		idx := lp.shortIndex(tok[pos])
		if idx < 0 || lp.flags[idx].Kind != Bool {
			return false, nil
		}
	}
	for pos := 1; pos < len(tok); pos++ {
		idx := lp.shortIndex(tok[pos])
		f := &lp.flags[idx]
		if !f.Count && lp.seen[idx] {
			return false, &ParseError{Kind: DuplicateFlag, Flag: f.Long}
		}
		lp.seen[idx] = true
		lp.record(f)
		if f.Count {
			lp.vals.flags[idx].count++
		} else {
			lp.vals.flags[idx].set = true
			lp.vals.flags[idx].value = true
		}
	}
	return true, nil
}

// store converts the raw text of a non-bool flag and keeps it.
func (lp *leafParser) store(idx int, raw string) *ParseError {
	f := &lp.flags[idx]
	if f.Validator != nil {
		if msg := f.Validator(raw); msg != "" {
			return &ParseError{Kind: InvalidValue, Flag: f.Long, Arg: raw, Message: msg}
		}
	}
	fv := &lp.vals.flags[idx]
	if f.List {
		if f.Kind == Choice && !contains(f.Choices, raw) {
			return &ParseError{Kind: InvalidValue, Flag: f.Long, Arg: raw, Suggestion: nearestChoice(f.Choices, raw)}
		}
		fv.list = append(fv.list, raw)
		return nil
	}
	if f.Kind == Choice {
		if !contains(f.Choices, raw) {
			return &ParseError{Kind: InvalidValue, Flag: f.Long, Arg: raw, Suggestion: nearestChoice(f.Choices, raw)}
		}
		fv.set, fv.value = true, raw
		return nil
	}
	v, ok := convert(f.Kind, raw)
	if !ok {
		return &ParseError{Kind: InvalidValue, Flag: f.Long, Arg: raw}
	}
	fv.set, fv.value = true, v
	return nil
}

func contains(list []string, s string) bool {
	for _, item := range list {
		if item == s {
			return true
		}
	}
	return false
}

// looksLikeNegativeNumber reports whether tok is a dash and then only ASCII
// digits.
func looksLikeNegativeNumber(tok string) bool {
	if len(tok) < 2 || tok[0] != '-' {
		return false
	}
	for i := 1; i < len(tok); i++ {
		if tok[i] < '0' || tok[i] > '9' {
			return false
		}
	}
	return true
}

// checkRequired reports, in this order, a missing required flag in
// declaration order (inherited first), a failed flag group of the leaf, and
// the first missing required positional.
func (lp *leafParser) checkRequired(scope []*Cmd) *ParseError {
	for i := range lp.flags {
		if f := &lp.flags[i]; f.Required && !lp.seen[i] {
			return &ParseError{Kind: MissingRequired, Flag: f.Long}
		}
	}
	if err := lp.enforceGroups(scope); err != nil {
		return err
	}
	for i := range lp.leaf.Positionals {
		if p := &lp.leaf.Positionals[i]; !p.Optional && i >= lp.filled {
			return &ParseError{Kind: MissingRequiredPositional, Positional: p.Name}
		}
	}
	return nil
}

// enforceGroups checks the leaf's own flag groups against the flags that
// appeared in any spelling; a default does not count.
func (lp *leafParser) enforceGroups(scope []*Cmd) *ParseError {
	for gi := range lp.leaf.FlagGroups {
		g := &lp.leaf.FlagGroups[gi]
		var appeared []string
		for _, member := range g.Flags {
			for i := range lp.flags {
				if lp.flags[i].Long == member && lp.seen[i] {
					appeared = append(appeared, member)
					break
				}
			}
		}
		violated := false
		switch g.Mode {
		case MutuallyExclusive:
			violated = len(appeared) > 1
		case RequiredOne:
			violated = len(appeared) == 0
		case RequiredExactlyOne:
			violated = len(appeared) != 1
		}
		if violated {
			shown := appeared
			if len(appeared) == 0 {
				shown = append([]string(nil), g.Flags...)
			}
			return &ParseError{
				Kind:       FlagGroupViolation,
				Group:      g.Name,
				GroupMode:  g.Mode,
				GroupFlags: shown,
				CmdPath:    commandPath(scope),
			}
		}
	}
	return nil
}

// commandPath is the root name and the command names, space-separated.
func commandPath(scope []*Cmd) string {
	out := scope[0].Name
	for _, c := range scope[1:] {
		out += " " + c.Name
	}
	return out
}
