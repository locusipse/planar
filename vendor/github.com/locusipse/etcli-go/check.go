package etcli

import (
	"fmt"
	"strings"
	"time"
)

// CheckError is the error Check returns: every defect of the tree, one per
// line in the message.
type CheckError struct {
	// Defects holds one entry per defect, each
	// "check: <command path>: <defect>", in the order the tree is walked.
	Defects []string
}

// Error returns the defects, one per line.
func (e *CheckError) Error() string { return strings.Join(e.Defects, "\n") }

// Check walks the tree and returns nil when it is valid, or a *CheckError
// listing every defect, not only the first. It reports each defect etcli-zig's
// cli.validate rejects when a program compiles (read with the Go types), two
// leaves with the same path after aliases are resolved, and, for each command
// with a handler, every mismatch between the handler's struct and the command.
//
// A program calls it in one test of its own; Run calls it too and panics with
// its error.
func Check(root Cmd) error {
	c := &checker{}
	c.node(&root, []string{root.Name}, nil)
	c.samePaths(&root)
	if len(c.defects) == 0 {
		return nil
	}
	return &CheckError{Defects: c.defects}
}

type checker struct {
	defects []string
	path    string
}

func (c *checker) add(format string, args ...any) {
	c.defects = append(c.defects, "check: "+c.path+": "+fmt.Sprintf(format, args...))
}

// node checks one command, then its children. inherited holds the flags of
// its ancestors, root first.
func (c *checker) node(n *Cmd, path []string, inherited []Flag) {
	c.path = strings.Join(path, " ")

	if !isToken(n.Name) {
		c.add("invalid command name %q; use letters, digits and hyphens, starting with a letter or digit and not ending in a hyphen", n.Name)
	}
	for i, alias := range n.Aliases {
		if !isToken(alias) {
			c.add("invalid command alias %q", alias)
		}
		if alias == n.Name {
			c.add("command alias %q duplicates the command name", alias)
		}
		for _, other := range n.Aliases[i+1:] {
			if alias == other {
				c.add("duplicate command alias %q", alias)
			}
		}
	}
	c.deprecation("command", n.Name, n.Deprecated)

	for i := range n.Cmds {
		for j := i + 1; j < len(n.Cmds); j++ {
			if name, ok := cmdNamesOverlap(&n.Cmds[i], &n.Cmds[j]); ok {
				c.add("duplicate sub-command name or alias %q under %q", name, n.Name)
			}
		}
	}

	combined := append(append([]Flag(nil), inherited...), n.Flags...)
	own := len(inherited) // flags at or after this index are the node's own

	// A pair of inherited flags was reported at the ancestor that declared the
	// later one, so only pairs with an own flag are reported here.
	for i := range combined {
		for j := i + 1; j < len(combined); j++ {
			if j < own {
				continue
			}
			if name, ok := flagNamesOverlap(&combined[i], &combined[j]); ok {
				c.add("duplicate flag long name or alias %q (or inherited)", name)
			}
		}
	}
	for i := range combined {
		f := &combined[i]
		if f.Kind != Bool {
			continue
		}
		for _, name := range append([]string{f.Long}, f.Aliases...) {
			if !strings.HasPrefix(name, "--") {
				continue
			}
			negated := "--no-" + name[2:]
			for j := range combined {
				if i < own && j < own {
					continue
				}
				if combined[j].Long == negated || contains(combined[j].Aliases, negated) {
					c.add("flag long name or alias %q (or inherited) collides with the implicit negation of %q", negated, name)
				}
			}
		}
	}
	for i := range combined {
		if combined[i].Short == 0 {
			continue
		}
		for j := i + 1; j < len(combined); j++ {
			if j >= own && combined[i].Short == combined[j].Short {
				c.add("duplicate flag short %q (or inherited)", "-"+string(combined[i].Short))
			}
		}
	}

	for i := range n.Flags {
		c.flag(&n.Flags[i])
	}

	seenOptional := false
	for i := range n.Positionals {
		p := &n.Positionals[i]
		if !isToken(p.Name) {
			c.add("invalid positional name %q; use letters, digits and hyphens, starting with a letter or digit and not ending in a hyphen", p.Name)
		}
		if p.Kind == Choice {
			c.add("positional %q cannot use kind Choice; choice is for flags only", p.Name)
		}
		if p.Kind < String || p.Kind > Choice {
			c.add("positional %q has an unknown kind %d", p.Name, int(p.Kind))
		}
		if p.Default != nil {
			if !defaultMatches(p.Kind, p.Default) {
				c.add("positional %q has a default of type %T but kind %s", p.Name, p.Default, p.Kind)
			} else if d, ok := p.Default.(time.Duration); ok && d < 0 {
				c.add("positional %q has a negative duration default", p.Name)
			}
			if !p.Optional {
				c.add("positional %q is required and has a default; make it Optional or drop the default", p.Name)
			}
		}
		if p.Optional {
			seenOptional = true
		} else if seenOptional {
			c.add("required positional %q follows an optional positional; declare required positionals first", p.Name)
		}
	}
	if n.Rest != "" && !isFieldToken(n.Rest) {
		c.add("invalid Rest name %q; use letters, digits and underscores, starting with a letter or digit", n.Rest)
	}
	c.fieldNames(n, combined, own)
	c.groups(n, combined)
	c.handler(n, combined)

	for i := range n.Cmds {
		child := &n.Cmds[i]
		c.node(child, append(append([]string(nil), path...), child.Name), combined)
	}
}

func (c *checker) deprecation(what, name string, d *Deprecation) {
	if d != nil && d.Message == "" && d.Replacement == "" {
		c.add("deprecated %s %q must have a message or a replacement", what, name)
	}
}

func (c *checker) flag(f *Flag) {
	if !isLong(f.Long) {
		c.add("invalid long flag %q; use --name with letters, digits and hyphens", f.Long)
	}
	for i, alias := range f.Aliases {
		if !isLong(alias) {
			c.add("invalid alias %q of flag %q; use --name with letters, digits and hyphens", alias, f.Long)
		}
		if alias == f.Long {
			c.add("flag alias %q duplicates the flag name", alias)
		}
		for _, other := range f.Aliases[i+1:] {
			if alias == other {
				c.add("duplicate alias %q of flag %q", alias, f.Long)
			}
		}
	}
	if f.Long == "--help" {
		c.add("flag long name %q is reserved by the parser", f.Long)
	}
	if contains(f.Aliases, "--help") {
		c.add("flag alias %q of flag %q is reserved by the parser", "--help", f.Long)
	}
	if f.Short == 'h' {
		c.add("short form -h of flag %q is reserved by the parser", f.Long)
	}
	if f.Short != 0 && !isAlnum(f.Short) {
		c.add("invalid short form %q of flag %q; use one ASCII letter or digit", string(f.Short), f.Long)
	}
	if f.Kind < String || f.Kind > Choice {
		c.add("flag %q has an unknown kind %d", f.Long, int(f.Kind))
	}

	if f.Kind == Choice {
		if len(f.Choices) == 0 {
			c.add("choice flag %q must declare Choices", f.Long)
		}
		if f.ValueName != "" {
			c.add("choice flag %q cannot set ValueName; the choice list is the placeholder", f.Long)
		}
		for i, choice := range f.Choices {
			if choice == "" {
				c.add("choice flag %q has an empty choice", f.Long)
			}
			for j := 0; j < len(choice); j++ {
				if !isSafeChar(choice[j]) {
					c.add("choice %q of flag %q has an unsafe character; use letters, digits and - _ . / @ %% + , =", choice, f.Long)
					break
				}
			}
			for _, other := range f.Choices[i+1:] {
				if choice == other {
					c.add("choice flag %q has the duplicate choice %q", f.Long, choice)
				}
			}
		}
		if d, ok := f.Default.(string); ok && !contains(f.Choices, d) {
			c.add("choice flag %q has a default %q that is not one of its choices", f.Long, d)
		}
	} else if len(f.Choices) != 0 {
		c.add("flag %q declares Choices but its kind is %s, not Choice", f.Long, f.Kind)
	}

	if f.Count {
		if f.Kind != Bool {
			c.add("count flag %q must have kind Bool; it takes no value", f.Long)
		}
		if f.List {
			c.add("flag %q cannot be both Count and List", f.Long)
		}
		if f.Required {
			c.add("count flag %q cannot be Required; it defaults to 0", f.Long)
		}
		if f.Default != nil {
			c.add("count flag %q cannot have a Default; 0 is the default", f.Long)
		}
		if f.ValueName != "" {
			c.add("count flag %q cannot set ValueName; it takes no value", f.Long)
		}
	}
	if f.List {
		if f.Kind != String && f.Kind != Path && f.Kind != Choice {
			c.add("list flag %q must have kind String, Path or Choice", f.Long)
		}
		if f.Default != nil {
			c.add("list flag %q cannot have a Default; the empty list is the default", f.Long)
		}
	}
	c.deprecation("flag", f.Long, f.Deprecated)
	if f.Kind == Bool && f.ValueName != "" {
		c.add("bool flag %q cannot set ValueName", f.Long)
	}
	if f.Default != nil {
		if !defaultMatches(f.Kind, f.Default) {
			c.add("flag %q has a default of type %T but kind %s", f.Long, f.Default, f.Kind)
		} else if d, ok := f.Default.(time.Duration); ok && d < 0 {
			c.add("flag %q has a negative duration default", f.Long)
		}
		if f.Required {
			c.add("flag %q is Required and has a Default; pick one", f.Long)
		}
	}
}

// defaultMatches reports whether d has the Go type the kind's default takes.
func defaultMatches(k Kind, d any) bool {
	switch k {
	case Bool:
		_, ok := d.(bool)
		return ok
	case Int:
		_, ok := d.(int64)
		return ok
	case Float:
		_, ok := d.(float64)
		return ok
	case Duration:
		_, ok := d.(time.Duration)
		return ok
	case String, Path, Choice:
		_, ok := d.(string)
		return ok
	}
	return false
}

// fieldNames reports two values of one command that map to one Go field.
func (c *checker) fieldNames(n *Cmd, flags []Flag, own int) {
	type named struct{ name, label string }
	var all []named
	for i := range flags {
		all = append(all, named{exportName(flags[i].Long), "flag " + flags[i].Long})
	}
	for i := range n.Positionals {
		all = append(all, named{exportName(n.Positionals[i].Name), "positional " + n.Positionals[i].Name})
	}
	if n.Rest != "" {
		all = append(all, named{exportName(n.Rest), "rest " + n.Rest})
	}
	for i := range all {
		for j := i + 1; j < len(all); j++ {
			if all[i].name == "" || all[i].name != all[j].name {
				continue
			}
			if j < own {
				continue // two inherited flags, reported where the later one is declared
			}
			c.add("generated field %q collides: %s and %s", all[i].name, all[i].label, all[j].label)
		}
	}
}

// groups checks the command's flag groups against the flags visible at it.
func (c *checker) groups(n *Cmd, visible []Flag) {
	for gi := range n.FlagGroups {
		g := &n.FlagGroups[gi]
		if !isToken(g.Name) {
			c.add("invalid flag group name %q", g.Name)
		}
		if g.Mode < MutuallyExclusive || g.Mode > RequiredExactlyOne {
			c.add("flag group %q has an unknown mode %d", g.Name, int(g.Mode))
		}
		for _, other := range n.FlagGroups[gi+1:] {
			if g.Name == other.Name {
				c.add("duplicate flag group name %q", g.Name)
			}
		}
		if len(g.Flags) == 0 {
			c.add("flag group %q must declare at least one flag", g.Name)
			continue
		}
		var resolved []*Flag
		var firstHidden, firstVisible, firstDeprecated, firstCurrent string
		var hiddenMix, deprecatedMix bool
		var requiredCount int
		var firstRequired, secondRequired string
		for mi, member := range g.Flags {
			f := resolveMember(member, visible)
			if f == nil {
				c.add("flag group %q references unknown flag %q; members must name visible flags", g.Name, member)
				continue
			}
			if member != f.Long {
				c.add("flag group %q references %q; use the canonical long flag %q", g.Name, member, f.Long)
			}
			for _, other := range g.Flags[mi+1:] {
				if o := resolveMember(other, visible); o != nil && o.Long == f.Long {
					c.add("flag group %q has the duplicate member %q", g.Name, f.Long)
				}
			}
			resolved = append(resolved, f)
			if f.Hidden {
				if firstVisible != "" && !hiddenMix {
					c.add("flag group %q mixes hidden flag %q with visible flag %q", g.Name, f.Long, firstVisible)
					hiddenMix = true
				}
				if firstHidden == "" {
					firstHidden = f.Long
				}
			} else {
				if firstHidden != "" && !hiddenMix {
					c.add("flag group %q mixes visible flag %q with hidden flag %q", g.Name, f.Long, firstHidden)
					hiddenMix = true
				}
				if firstVisible == "" {
					firstVisible = f.Long
				}
			}
			if f.Deprecated != nil {
				if firstCurrent != "" && !deprecatedMix {
					c.add("flag group %q mixes deprecated flag %q with current flag %q", g.Name, f.Long, firstCurrent)
					deprecatedMix = true
				}
				if firstDeprecated == "" {
					firstDeprecated = f.Long
				}
			} else {
				if firstDeprecated != "" && !deprecatedMix {
					c.add("flag group %q mixes current flag %q with deprecated flag %q", g.Name, f.Long, firstDeprecated)
					deprecatedMix = true
				}
				if firstCurrent == "" {
					firstCurrent = f.Long
				}
			}
			if f.Required {
				requiredCount++
				if requiredCount == 1 {
					firstRequired = f.Long
				} else if requiredCount == 2 {
					secondRequired = f.Long
				}
			}
		}
		if requiredCount >= 2 && (g.Mode == MutuallyExclusive || g.Mode == RequiredExactlyOne) {
			c.add("flag group %q has the incompatible mode %s because the required members %q and %q cannot both be satisfied", g.Name, g.Mode, firstRequired, secondRequired)
		}
	}
}

// resolveMember finds the visible flag a group member names, by long name,
// alias or -x form.
func resolveMember(member string, visible []Flag) *Flag {
	for i := range visible {
		f := &visible[i]
		if member == f.Long || contains(f.Aliases, member) {
			return f
		}
		if f.Short != 0 && len(member) == 2 && member[0] == '-' && rune(member[1]) == f.Short {
			return f
		}
	}
	return nil
}

// handler checks the match between the handler's struct and the command.
func (c *checker) handler(n *Cmd, flags []Flag) {
	if !n.Run.declared() {
		return
	}
	if n.Run.call == nil {
		c.add("handler function is nil")
	}
	for _, d := range bind(n.Run.args, targets(flags, n)).defects {
		c.add("handler: %s", d)
	}
}

// samePaths reports two leaves whose command paths are the same once
// aliases are resolved.
func (c *checker) samePaths(root *Cmd) {
	type leaf struct {
		nodes []*Cmd
	}
	var leaves []leaf
	var walk func(n *Cmd, nodes []*Cmd)
	walk = func(n *Cmd, nodes []*Cmd) {
		if len(nodes) > 0 && (n.Run.declared() || len(n.Cmds) == 0) {
			leaves = append(leaves, leaf{append([]*Cmd(nil), nodes...)})
		}
		for i := range n.Cmds {
			walk(&n.Cmds[i], append(nodes, &n.Cmds[i]))
		}
	}
	walk(root, nil)
	canonical := func(nodes []*Cmd) string {
		names := []string{root.Name}
		for _, n := range nodes {
			names = append(names, n.Name)
		}
		return strings.Join(names, " ")
	}
	for i := range leaves {
		for j := i + 1; j < len(leaves); j++ {
			a, b := leaves[i].nodes, leaves[j].nodes
			if len(a) != len(b) {
				continue
			}
			same := true
			for k := range a {
				if _, ok := cmdNamesOverlap(a[k], b[k]); !ok && a[k] != b[k] {
					same = false
					break
				}
			}
			if same {
				c.path = canonical(a)
				c.add("the command path is the same as that of %q after aliases are resolved", canonical(b))
			}
		}
	}
}

// cmdNamesOverlap reports a name or alias two commands share.
func cmdNamesOverlap(a, b *Cmd) (string, bool) {
	for _, x := range append([]string{a.Name}, a.Aliases...) {
		for _, y := range append([]string{b.Name}, b.Aliases...) {
			if x == y {
				return x, true
			}
		}
	}
	return "", false
}

// flagNamesOverlap reports a long name or alias two flags share.
func flagNamesOverlap(a, b *Flag) (string, bool) {
	for _, x := range append([]string{a.Long}, a.Aliases...) {
		for _, y := range append([]string{b.Long}, b.Aliases...) {
			if x == y {
				return x, true
			}
		}
	}
	return "", false
}

func isAlnum[T byte | rune](c T) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

// isToken reports whether s is a command, positional or group name: letters,
// digits and hyphens, starting with a letter or digit and not ending in a
// hyphen.
func isToken(s string) bool {
	if s == "" || !isAlnum(s[0]) || s[len(s)-1] == '-' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if !isAlnum(s[i]) && s[i] != '-' {
			return false
		}
	}
	return true
}

// isLong reports whether s is --name with name a token.
func isLong(s string) bool {
	return strings.HasPrefix(s, "--") && len(s) > 2 && isToken(s[2:])
}

// isFieldToken reports whether s is a Rest name: letters, digits and
// underscores, starting with a letter or digit.
func isFieldToken(s string) bool {
	if s == "" || !isAlnum(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		if !isAlnum(s[i]) && s[i] != '_' {
			return false
		}
	}
	return true
}

func isSafeChar(c byte) bool {
	return isAlnum(c) || strings.IndexByte("-_./@%+,=", c) >= 0
}
