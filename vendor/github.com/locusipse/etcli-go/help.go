package etcli

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// HelpOptions are the rendering options of a help page. The zero value is
// etcli-zig's defaults: hidden commands and flags left out, deprecated ones
// shown, the wide layout and no colour.
type HelpOptions struct {
	// IncludeHidden shows hidden commands and flags too.
	IncludeHidden bool
	// ExcludeDeprecated leaves out deprecated commands and flags.
	ExcludeDeprecated bool
	// Width, when it is greater than zero and at most 48, switches the tables
	// to the compact layout: shorter label columns and each description on its
	// own line. Descriptions are never wrapped. Zero means no width.
	Width int
	// Color wraps section headers in bold and command and flag names in cyan.
	Color bool
}

const (
	ansiBold   = "\x1b[1m"
	ansiAccent = "\x1b[36m"
	ansiReset  = "\x1b[0m"
)

// WriteHelp writes the help page of the command at path, a list of canonical
// command names that is empty for the root. A path that names no command
// writes the root's page. It is the page Dispatch writes for the same path.
func WriteHelp(w io.Writer, root Cmd, path []string, opts HelpOptions) error {
	_, err := io.WriteString(w, helpText(&root, path, opts))
	return err
}

// helpText renders the page for path.
func helpText(root *Cmd, path []string, o HelpOptions) string {
	node, inherited, ok := resolvePath(root, path)
	if !ok {
		node, inherited, path = root, nil, nil
	}
	h := helper{o: o}
	flags := append(append([]Flag(nil), inherited...), node.Flags...)

	var b strings.Builder
	fullPath := node.Name
	if len(path) > 0 {
		fullPath = strings.Join(path, " ")
	}
	b.WriteString(fullPath + "\n")
	switch {
	case node.LongDesc != "":
		b.WriteString("\n" + node.LongDesc + "\n")
	case node.Desc != "":
		b.WriteString("\n  " + node.Desc + "\n")
	}

	usage := "\n" + h.bold("USAGE:") + "\n  " + fullPath
	if h.hasVisibleFlags(flags) {
		usage += " [flags]"
	}
	if h.hasVisibleCmds(node.Cmds) {
		usage += " <command>"
	}
	for _, p := range node.Positionals {
		if !p.Optional {
			usage += " <" + p.Name + ">"
		} else {
			usage += " [" + p.Name + "]"
		}
	}
	b.WriteString(usage + "\n")

	if h.hasVisibleCmds(node.Cmds) {
		b.WriteString("\n" + h.bold("COMMANDS:") + "\n")
		for i := range node.Cmds {
			c := &node.Cmds[i]
			if !h.visibleCmd(c) {
				continue
			}
			label := c.Name
			for _, alias := range c.Aliases {
				label += ", " + alias
			}
			if h.compact() {
				b.WriteString("  " + h.accent(label))
				if c.Deprecated != nil {
					b.WriteString(deprecationSuffix(c.Deprecated))
				}
				b.WriteString("\n")
				if c.Desc != "" {
					b.WriteString("      " + c.Desc + "\n")
				}
				continue
			}
			b.WriteString("  " + h.accent(label) + padTo(label, 16))
			b.WriteString(c.Desc)
			if c.Deprecated != nil {
				b.WriteString(deprecationSuffix(c.Deprecated))
			}
			b.WriteString("\n")
		}
	}

	if h.hasVisibleFlags(flags) {
		b.WriteString("\n" + h.bold("FLAGS:") + "\n")
		for i := range flags {
			if h.visibleFlag(&flags[i]) {
				b.WriteString("  " + h.flagLine(&flags[i]) + "\n")
			}
		}
	}

	if h.hasVisibleGroups(node.FlagGroups, flags) {
		b.WriteString("\n" + h.bold("FLAG GROUPS:") + "\n")
		for i := range node.FlagGroups {
			if g := &node.FlagGroups[i]; h.visibleGroup(g, flags) {
				b.WriteString("  " + h.groupLine(g) + "\n")
			}
		}
	}

	if h.hasVisibleEnv(flags) {
		b.WriteString("\n" + h.bold("ENVIRONMENT:") + "\n")
		for i := range flags {
			f := &flags[i]
			if !h.visibleFlag(f) || f.Env == "" {
				continue
			}
			width := 22
			if h.compact() {
				width = 16
			}
			b.WriteString("  " + f.Env + padTo(f.Env, width) + "Run fallback for " + f.Long + "; Parse/Dispatch env-unaware\n")
		}
	}

	if len(node.Positionals) > 0 {
		b.WriteString("\n" + h.bold("POSITIONAL ARGUMENTS:") + "\n")
		width := 14
		if h.compact() {
			width = 8
		}
		for i := range node.Positionals {
			p := &node.Positionals[i]
			b.WriteString("  <" + p.Name + ">" + padTo(p.Name, width) + "(" + p.Kind.String() + ")")
			if p.Optional {
				b.WriteString(" optional")
			}
			if p.Default != nil {
				b.WriteString(" default=" + renderDefault(p.Default))
			}
			if p.Desc != "" {
				b.WriteString(" — " + p.Desc)
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

// resolvePath finds the command at path, with the flags of its ancestors,
// root first.
func resolvePath(root *Cmd, path []string) (*Cmd, []Flag, bool) {
	node := root
	var inherited []Flag
	for _, name := range path {
		var next *Cmd
		for i := range node.Cmds {
			if node.Cmds[i].Name == name {
				next = &node.Cmds[i]
				break
			}
		}
		if next == nil {
			return nil, nil, false
		}
		inherited = append(inherited, node.Flags...)
		node = next
	}
	return node, inherited, true
}

// helper renders under one set of options.
type helper struct{ o HelpOptions }

func (h helper) compact() bool { return h.o.Width > 0 && h.o.Width <= 48 }

func (h helper) bold(s string) string {
	if h.o.Color {
		return ansiBold + s + ansiReset
	}
	return s
}

// accent colours a name. Callers pad from the uncoloured text.
func (h helper) accent(s string) string {
	if h.o.Color {
		return ansiAccent + s + ansiReset
	}
	return s
}

func (h helper) visibleCmd(c *Cmd) bool {
	if c.Hidden && !h.o.IncludeHidden {
		return false
	}
	return !(c.Deprecated != nil && h.o.ExcludeDeprecated)
}

func (h helper) visibleFlag(f *Flag) bool {
	if f.Hidden && !h.o.IncludeHidden {
		return false
	}
	return !(f.Deprecated != nil && h.o.ExcludeDeprecated)
}

func (h helper) hasVisibleCmds(cmds []Cmd) bool {
	for i := range cmds {
		if h.visibleCmd(&cmds[i]) {
			return true
		}
	}
	return false
}

func (h helper) hasVisibleFlags(flags []Flag) bool {
	for i := range flags {
		if h.visibleFlag(&flags[i]) {
			return true
		}
	}
	return false
}

func (h helper) hasVisibleEnv(flags []Flag) bool {
	for i := range flags {
		if h.visibleFlag(&flags[i]) && flags[i].Env != "" {
			return true
		}
	}
	return false
}

// visibleGroup reports whether every member of the group is a visible flag.
func (h helper) visibleGroup(g *FlagGroup, flags []Flag) bool {
	if len(g.Flags) == 0 {
		return false
	}
	for _, member := range g.Flags {
		found := false
		for i := range flags {
			if flags[i].Long == member {
				if !h.visibleFlag(&flags[i]) {
					return false
				}
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func (h helper) hasVisibleGroups(groups []FlagGroup, flags []Flag) bool {
	for i := range groups {
		if h.visibleGroup(&groups[i], flags) {
			return true
		}
	}
	return false
}

func (h helper) flagLine(f *Flag) string {
	label := f.Long
	if f.Short != 0 {
		label += ", -" + string(f.Short)
	}
	for _, alias := range f.Aliases {
		label += ", " + alias
	}
	width := 22
	if h.compact() {
		width = 16
	}
	out := h.accent(label) + padTo(label, width) + "(" + flagKindLabel(f) + ")"
	if f.List || f.Count {
		out += " (repeatable)"
	}
	if f.Required {
		out += " required"
	}
	if f.Default != nil {
		out += " default=" + renderDefault(f.Default)
	}
	if f.Desc != "" {
		if h.compact() {
			out += "\n      " + f.Desc
		} else {
			out += " — " + f.Desc
		}
	}
	if f.Deprecated != nil {
		out += deprecationSuffix(f.Deprecated)
	}
	return out
}

func (h helper) groupLine(g *FlagGroup) string {
	width := 20
	if h.compact() {
		width = 14
	}
	out := g.Name + padTo(g.Name, width) + g.Mode.label() + ": " + strings.Join(g.Flags, ", ")
	if g.Desc != "" {
		if h.compact() {
			out += "\n      " + g.Desc
		} else {
			out += " — " + g.Desc
		}
	}
	return out
}

// flagKindLabel is the kind name, count for a count flag, or the a|b|c list
// of a choice flag.
func flagKindLabel(f *Flag) string {
	if f.Count {
		return "count"
	}
	if f.Kind == Choice {
		return strings.Join(f.Choices, "|")
	}
	return f.Kind.String()
}

// deprecationSuffix is " (deprecated[; use <replacement>][; <message>])".
func deprecationSuffix(d *Deprecation) string {
	out := " (deprecated"
	if d.Replacement != "" {
		out += "; use " + d.Replacement
	}
	if d.Message != "" {
		out += "; " + d.Message
	}
	return out + ")"
}

// renderDefault writes a default as help shows it: strings quoted, durations
// in the largest unit that divides them.
func renderDefault(d any) string {
	switch v := d.(type) {
	case bool:
		return strconv.FormatBool(v)
	case string:
		return `"` + v + `"`
	case int64:
		return strconv.FormatInt(v, 10)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case time.Duration:
		return formatDuration(v)
	}
	return fmt.Sprint(d)
}

// padTo is the spaces that bring s to width columns, or two spaces when s is
// already that wide.
func padTo(s string, width int) string {
	if len(s) >= width {
		return "  "
	}
	return strings.Repeat(" ", width-len(s))
}
