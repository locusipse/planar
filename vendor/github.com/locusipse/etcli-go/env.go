package etcli

// WithEnv returns a new slice holding argv with the environment fallbacks
// inserted, for a program that parses with Parse: Parse(root, WithEnv(root,
// argv, lookup)). It resolves the command path from argv as Parse does, then
// takes each flag visible at that path, hidden ones included, that has Env
// set and does not appear in argv in any spelling before --. When lookup has
// a value for its variable, the flag is inserted just after the last command
// name of the path, as --long value, or --long=value for a bool flag.
//
// No flag is filled when another member of a RequiredExactlyOne or
// MutuallyExclusive group that holds it, among the groups of the root and of
// every command on the path, appears in argv; and nothing is inserted when
// argv is the program name and a path that names a group, so that the group's
// help shows. Inserted values go through the normal parser, so a bad value
// fails there. argv is not changed.
func WithEnv(root Cmd, argv []string, lookup func(string) (string, bool)) []string {
	return withEnv(&root, argv, lookup)
}

func withEnv(root *Cmd, argv []string, lookup func(string) (string, bool)) []string {
	if len(argv) == 0 {
		return append([]string(nil), argv...)
	}
	path := resolveCommandPath(root, argv)
	last := root
	if len(path) > 0 {
		last = path[len(path)-1]
	}
	if len(argv) == len(path)+1 && len(last.Cmds) > 0 {
		return append([]string(nil), argv...)
	}

	out := []string{argv[0]}
	injected := false
	inject := func() {
		out = append(out, envFallbacks(root, path, argv, lookup)...)
		injected = true
	}
	if len(path) == 0 {
		inject()
	}

	scope := []*Cmd{root}
	current := root
	passthrough := false
	for i := 1; i < len(argv); i++ {
		tok := argv[i]
		out = append(out, tok)
		if tok == "" {
			continue
		}
		if passthrough || tok[0] != '-' || tok == "-" {
			if !passthrough {
				if child := findChild(current, tok); child != nil {
					scope = append(scope, child)
					current = child
					if !injected && len(scope)-1 == len(path) {
						inject()
					}
				}
			}
			continue
		}
		if tok == "--" {
			passthrough = true
			continue
		}
		if flagWantsValue(scope, tok) {
			i++
			if i < len(argv) {
				out = append(out, argv[i])
			}
		}
	}
	if !injected {
		inject()
	}
	return out
}

// resolveCommandPath resolves the command path from argv as Parse does.
func resolveCommandPath(root *Cmd, argv []string) []*Cmd {
	scope := []*Cmd{root}
	current := root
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
				}
			}
			continue
		}
		if tok == "--" {
			passthrough = true
			continue
		}
		if flagWantsValue(scope, tok) {
			i++
		}
	}
	return scope[1:]
}

// envFallbacks lists the tokens to insert for the command at path.
func envFallbacks(root *Cmd, path []*Cmd, argv []string, lookup func(string) (string, bool)) []string {
	var flags []Flag
	groups := append([]FlagGroup(nil), root.FlagGroups...)
	flags = append(flags, root.Flags...)
	for _, node := range path {
		flags = append(flags, node.Flags...)
		groups = append(groups, node.FlagGroups...)
	}
	var out []string
	for i := range flags {
		f := &flags[i]
		if f.Env == "" || argvHasFlag(flags, argv, f) || groupPartnerInArgv(flags, groups, f, argv) {
			continue
		}
		value, ok := lookup(f.Env)
		if !ok {
			continue
		}
		if f.Kind == Bool {
			out = append(out, f.Long+"="+value)
		} else {
			out = append(out, f.Long, value)
		}
	}
	return out
}

// groupPartnerInArgv reports whether another member of an exactly-one or
// mutually-exclusive group that holds target appears in argv.
func groupPartnerInArgv(flags []Flag, groups []FlagGroup, target *Flag, argv []string) bool {
	for _, g := range groups {
		if g.Mode == RequiredOne || !contains(g.Flags, target.Long) {
			continue
		}
		for _, name := range g.Flags {
			if name == target.Long {
				continue
			}
			for i := range flags {
				if flags[i].Long == name && argvHasFlag(flags, argv, &flags[i]) {
					return true
				}
			}
		}
	}
	return false
}

// argvHasFlag reports whether target appears in argv before -- in any
// spelling: long, alias, --x=v, --no-x, the short form alone, an attached
// short value or inside a bool bundle. The value token of another flag does
// not count.
func argvHasFlag(flags []Flag, argv []string, target *Flag) bool {
	for i := 1; i < len(argv); i++ {
		tok := argv[i]
		if tok == "" {
			continue
		}
		if tok == "--" {
			break
		}
		if len(tok) < 2 || tok[0] != '-' {
			continue
		}
		if tokenNamesFlag(flags, target, tok) {
			return true
		}
		if tokenWantsSeparatedValue(flags, tok) {
			i++
		}
	}
	return false
}

func tokenNamesFlag(flags []Flag, target *Flag, tok string) bool {
	if tok[1] == '-' {
		if flagLongMatches(target, tok) {
			return true
		}
		if target.Kind == Bool && flagNegationMatches(target, tok) {
			return true
		}
		for _, name := range append([]string{target.Long}, target.Aliases...) {
			if len(tok) > len(name) && tok[:len(name)] == name && tok[len(name)] == '=' {
				return true
			}
		}
		return false
	}
	return shortTokenNamesFlag(flags, target, tok)
}

func shortTokenNamesFlag(flags []Flag, target *Flag, tok string) bool {
	if target.Short == 0 {
		return false
	}
	want := target.Short
	if len(tok) == 2 {
		return rune(tok[1]) == want
	}
	first := shortFlag(flags, tok[1])
	if first == nil {
		return false
	}
	if first.Kind != Bool {
		return rune(tok[1]) == want
	}
	for pos := 1; pos < len(tok); pos++ {
		f := shortFlag(flags, tok[pos])
		if f == nil || f.Kind != Bool {
			return false
		}
	}
	if target.Kind != Bool {
		return false
	}
	for pos := 1; pos < len(tok); pos++ {
		if rune(tok[pos]) == want {
			return true
		}
	}
	return false
}

func shortFlag(flags []Flag, c byte) *Flag {
	for i := range flags {
		if flags[i].Short != 0 && flags[i].Short == rune(c) {
			return &flags[i]
		}
	}
	return nil
}

func tokenWantsSeparatedValue(flags []Flag, tok string) bool {
	if tok[1] == '-' {
		for i := range flags {
			if flagLongMatches(&flags[i], tok) {
				return flags[i].Kind != Bool
			}
		}
		return false
	}
	if len(tok) == 2 {
		if f := shortFlag(flags, tok[1]); f != nil {
			return f.Kind != Bool
		}
	}
	return false
}
