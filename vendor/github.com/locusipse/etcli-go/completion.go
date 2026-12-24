package etcli

import (
	"context"
	"fmt"
	"io"
	"strings"
)

// Shell names a shell WriteCompletion writes a completion script for.
type Shell int

// The supported shells.
const (
	Bash Shell = iota
	Zsh
	Fish
)

// String returns the shell's name: bash, zsh or fish.
func (s Shell) String() string {
	switch s {
	case Bash:
		return "bash"
	case Zsh:
		return "zsh"
	case Fish:
		return "fish"
	}
	return "unknown"
}

// ParseShell returns the shell called name (bash, zsh or fish) and whether
// there is one.
func ParseShell(name string) (Shell, bool) {
	for _, s := range []Shell{Bash, Zsh, Fish} {
		if s.String() == name {
			return s, true
		}
	}
	return 0, false
}

// WriteCompletion writes the completion script of root's command tree for
// shell to w. The script completes subcommand names and aliases, the flags of
// the command being typed with those of its ancestors (--long, aliases, -s and
// the reserved --help and -h), the values of Choice flags, and file names for
// Path flags and Path positionals. It also completes a value written as
// --flag=VALUE or -fVALUE, and it stops offering flags and commands after a
// lone --. zsh and fish show each command's and flag's Desc beside it; bash
// has no place for descriptions. Hidden commands and flags are left out;
// deprecated ones are offered, as in help. The script depends on the tree
// alone: it never calls the program.
//
// Differences from etcli-zig, all deliberate (see CHANGELOG.md):
//   - Aliases of commands are offered and followed; etcli-zig offers none.
//   - A Path positional completes file names; etcli-zig's offers nothing.
//   - There are no completion hints. A Choice flag completes its Choices and a
//     Path flag or positional completes files; there is no directories-only
//     hint, no fixed values for other positionals and no dynamic completion
//     (a script that asks the program for values).
//   - There is no option to include hidden entries: the signature has none.
//   - zsh's script keeps the walk in the variable node, because etcli-zig's
//     declares path, which is tied to $PATH in zsh.
//
// WriteCompletion does not call Check and does not modify root. It does not
// rely on the tree being checked: every name and choice is quoted for the
// shell and compared as text, never expanded, so a choice such as $(cmd)
// is offered as is. It returns an error only for an invalid shell or a failed
// write.
func WriteCompletion(w io.Writer, root Cmd, shell Shell) error {
	nodes := completionNodes(&root)
	var script string
	switch shell {
	case Bash:
		script = posixScript(&root, nodes, false)
	case Zsh:
		script = posixScript(&root, nodes, true)
	case Fish:
		script = fishScript(&root, nodes)
	default:
		return fmt.Errorf("etcli: invalid shell %d", int(shell))
	}
	_, err := io.WriteString(w, script)
	return err
}

// completionArgs is the handler struct of the completion built-in.
type completionArgs struct{ Shell string }

// completionShells are the words the built-in's positional accepts, in the
// order its error line and its completion list them.
var completionShells = []string{"bash", "zsh", "fish"}

// withCompletion returns root with a "completion <shell>" command added, the
// one Options.Completion asks for. The command writes the script of the whole
// tree, itself included, to w. The caller's tree is not touched: the
// children are copied.
func withCompletion(root Cmd, w io.Writer) Cmd {
	cmd := Cmd{
		Name: "completion",
		Desc: "Print the shell completion script",
		Positionals: []Positional{{
			Name: "shell",
			Desc: "The shell: " + strings.Join(completionShells, ", ") + ".",
			Validator: func(s string) string {
				if _, ok := ParseShell(s); !ok {
					return "expected bash, zsh or fish"
				}
				return ""
			},
			values: completionShells,
		}},
	}
	out := root
	out.Cmds = append(append([]Cmd(nil), root.Cmds...), cmd)
	last := &out.Cmds[len(out.Cmds)-1]
	last.Run = Handle(func(_ context.Context, a *completionArgs) error {
		if shell, ok := ParseShell(a.Shell); ok {
			_ = WriteCompletion(w, out, shell) // a failed write is ignored, as Run does
		}
		return nil
	})
	return out
}

// compItem is one word the scripts offer and the description beside it.
type compItem struct{ word, desc string }

// compFlag is one flag as the scripts see it.
type compFlag struct {
	words   []string // --long, its aliases, then -s
	desc    string
	value   bool     // takes a value
	choices []string // the values of a Choice flag
	file    bool     // the value is a path
}

// compPos is what one positional slot completes: files, fixed values or
// nothing.
type compPos struct {
	file   bool
	values []string
}

// compNode is one command whose position the scripts recognise. key is "/"
// for the root and the canonical names joined by "/" below it.
type compNode struct {
	key   string
	cmds  []compItem  // the spellings offered after this command
	trans [][2]string // each spelling and the key it leads to
	flags []compFlag  // own and inherited, root first
	pos   []compPos   // one per declared positional
}

// completionNodes walks the tree in declaration order, leaving out hidden
// commands and everything below them and hidden flags.
func completionNodes(root *Cmd) []compNode {
	var out []compNode
	h := helper{}
	var walk func(c *Cmd, key string, inherited []Flag)
	walk = func(c *Cmd, key string, inherited []Flag) {
		flags := append(append([]Flag(nil), inherited...), c.Flags...)
		n := compNode{key: key}
		for i := range flags {
			if f := &flags[i]; h.visibleFlag(f) {
				n.flags = append(n.flags, newCompFlag(f))
			}
		}
		n.flags = append(n.flags, compFlag{words: []string{"--help", "-h"}, desc: "Show help"})
		for _, p := range c.Positionals {
			n.pos = append(n.pos, compPos{file: p.Kind == Path, values: p.values})
		}
		for i := range c.Cmds {
			child := &c.Cmds[i]
			if !h.visibleCmd(child) {
				continue
			}
			to := strings.TrimSuffix(key, "/") + "/" + child.Name
			for _, word := range append([]string{child.Name}, child.Aliases...) {
				n.cmds = append(n.cmds, compItem{word, child.Desc})
				n.trans = append(n.trans, [2]string{word, to})
			}
		}
		out = append(out, n)
		for i := range c.Cmds {
			if h.visibleCmd(&c.Cmds[i]) {
				walk(&c.Cmds[i], strings.TrimSuffix(key, "/")+"/"+c.Cmds[i].Name, flags)
			}
		}
	}
	walk(root, "/", nil)
	return out
}

func newCompFlag(f *Flag) compFlag {
	cf := compFlag{words: append([]string{f.Long}, f.Aliases...), desc: f.Desc}
	if f.Short != 0 {
		cf.words = append(cf.words, "-"+string(f.Short))
	}
	cf.value = f.Kind != Bool && !f.Count
	if f.Kind == Choice {
		cf.choices = f.Choices
	}
	cf.file = f.Kind == Path
	return cf
}

func (n *compNode) flagItems() []compItem {
	var out []compItem
	for _, f := range n.flags {
		for _, w := range f.words {
			out = append(out, compItem{w, f.desc})
		}
	}
	return out
}

// ident makes a name safe in a shell function name.
func ident(name string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '_'
	}, name)
}

// shq quotes s for bash and zsh.
func shq(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// fq quotes s for fish.
func fq(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s) + "'"
}

func quoteAll(q func(string) string, words []string) []string {
	out := make([]string, len(words))
	for i, w := range words {
		out[i] = q(w)
	}
	return out
}

// posixScript writes the bash script, or the zsh one when zsh is true. Both
// follow the words typed so far to find the command, skipping the value of a
// flag that takes one and stopping at --, then offer what fits there. The
// words are only ever compared as text: nothing from the tree is expanded.
func posixScript(root *Cmd, nodes []compNode, zsh bool) string {
	var b strings.Builder
	line := func(s string) { b.WriteString(s + "\n") }
	fn := "_" + ident(root.Name)

	// words offers fixed values that start with $val, each with $pre in
	// front.
	words := func(vals []string) string {
		list := strings.Join(quoteAll(shq, vals), " ")
		if zsh {
			return `[[ -n $pre ]] && compset -P "$pre"; compadd -- ` + list
		}
		return `for w in ` + list + `; do [[ $w == "$val"* ]] && COMPREPLY+=("$pre$w"); done`
	}
	// described offers names with their descriptions where the shell can show
	// them. The tag is zsh's.
	described := func(tag string, items []compItem) string {
		names := make([]string, len(items))
		for i, it := range items {
			names[i] = it.word
		}
		if !zsh {
			return words(names)
		}
		entries := make([]string, len(items))
		for i, it := range items {
			entries[i] = shq(strings.ReplaceAll(it.word, ":", `\:`) + ":" + it.desc)
		}
		return "d=(" + strings.Join(entries, " ") + "); _describe -t " + tag + " " + tag + " d"
	}
	// files: bash needs compopt so that a folder gets its slash and no
	// space, and a read loop so that names with spaces stay whole (mapfile
	// is not in bash 3.2).
	files := `compopt -o filenames 2>/dev/null; while IFS= read -r w; do COMPREPLY+=("$pre$w"); done < <(compgen -f -- "$val")`
	first := "1"
	if zsh {
		files = `[[ -n $pre ]] && compset -P "$pre"; _files`
		first = "2"
		line("#compdef " + root.Name)
		line("# zsh completion for " + root.Name)
		line("# Generated by etcli-go. Load it with: source <(" + root.Name + " completion zsh)")
	} else {
		line("# bash completion for " + root.Name)
		line("# Generated by etcli-go. Load it with: source <(" + root.Name + " completion bash)")
	}
	line("")
	line(fn + "() {")
	// The variable is not called path: in zsh that is tied to $PATH.
	if zsh {
		line("    local cur cword=$CURRENT node='/' w i npos=0 dd=0 want flag val pre d")
		line("    cur=${words[cword]}")
	} else {
		line("    local cur cword=0 node='/' w i npos=0 dd=0 want flag val pre")
		line("    local -a words=()")
		line("    local n=0 k glue=0 merged=0 split=0")
		line("    COMPREPLY=()")
		line("    # bash splits --flag=value at the = into three words; join them.")
		line("    for ((k = 0; k < ${#COMP_WORDS[@]}; k++)); do")
		line("        w=${COMP_WORDS[k]}")
		line("        if ((n > 1 && glue)); then")
		line("            words[n - 1]=${words[n - 1]}$w; glue=0; merged=1")
		line("        elif ((n > 1)) && [[ $w == = && ${words[n - 1]} == -* ]]; then")
		line("            words[n - 1]=${words[n - 1]}=; glue=1; merged=1")
		line("        else")
		line("            words[n]=$w; n=$((n + 1)); glue=0; merged=0")
		line("        fi")
		line("        if ((k == COMP_CWORD)); then cword=$((n - 1)); split=$merged; fi")
		line("    done")
		line("    cur=${words[cword]}")
	}
	line("    for ((i = " + first + "; i < cword; i++)); do")
	line("        w=${words[i]}")
	line("        if ((dd)); then")
	line("            [[ -n $w ]] && npos=$((npos + 1))")
	line("            continue")
	line("        fi")
	line(`        case "$node|$w" in`)
	for _, n := range nodes {
		var pats []string
		for _, f := range n.flags {
			if f.value {
				for _, w := range f.words {
					pats = append(pats, shq(n.key+"|"+w))
				}
			}
		}
		if len(pats) > 0 {
			line("            " + strings.Join(pats, "|") + ") i=$((i + 1)); ((i == cword)) && want=$w ;;")
		}
		for _, t := range n.trans {
			line("            " + shq(n.key+"|"+t[0]) + ") node=" + shq(t[1]) + " ;;")
		}
	}
	line("            *'|--') dd=1 ;;")
	line("            *'|' | *'|'-?*) ;;")
	line("            *) npos=$((npos + 1)) ;;")
	line("        esac")
	line("    done")
	line("    val=$cur")
	line("    if [[ -n $want ]]; then")
	line("        flag=$want")
	line("    elif ((!dd)); then")
	line("        case $cur in")
	line("            --*=*) flag=${cur%%=*}; val=${cur#*=}; pre=$flag= ;;")
	line("            --*) ;;")
	line("            -?*) flag=${cur:0:2}; val=${cur:2}; pre=$flag ;;")
	line("        esac")
	line("    fi")
	if !zsh {
		line("    # A value bash split off is replaced alone, without the flag.")
		line("    if ((split)); then pre=; fi")
	}
	line(`    case "$node|$flag" in`)
	for _, n := range nodes {
		for _, f := range n.flags {
			if !f.value {
				continue
			}
			action := ""
			switch {
			case len(f.choices) > 0:
				action = words(f.choices) + "; "
			case f.file:
				action = files + "; "
			}
			pats := make([]string, len(f.words))
			for i, w := range f.words {
				pats[i] = shq(n.key + "|" + w)
			}
			line("        " + strings.Join(pats, "|") + ") " + action + "return 0 ;;")
		}
	}
	line("    esac")
	line("    if ((!dd)); then")
	line("        if [[ $cur == -* ]]; then")
	line(`            case "$node" in`)
	for _, n := range nodes {
		line("                " + shq(n.key) + ") " + described("options", n.flagItems()) + " ;;")
	}
	line("            esac")
	line("            return 0")
	line("        fi")
	line(`        case "$node" in`)
	for _, n := range nodes {
		if len(n.cmds) > 0 {
			line("            " + shq(n.key) + ") " + described("commands", n.cmds) + " ;;")
		}
	}
	line("        esac")
	line("    fi")
	line(`    case "$node|$npos" in`)
	for _, n := range nodes {
		for i, p := range n.pos {
			key := shq(fmt.Sprintf("%s|%d", n.key, i))
			switch {
			case p.file:
				line("        " + key + ") " + files + " ;;")
			case len(p.values) > 0:
				line("        " + key + ") " + words(p.values) + " ;;")
			}
		}
	}
	line("    esac")
	line("}")
	line("")
	if zsh {
		line(`if [ "$funcstack[1]" = ` + shq(fn) + ` ]; then`)
		line(`    ` + fn + ` "$@"`)
		line("else")
		line("    compdef " + fn + " " + shq(root.Name))
		line("fi")
	} else {
		line("complete -F " + fn + " " + shq(root.Name))
	}
	return b.String()
}

// fishScript writes the fish script. A helper function finds the command
// from the words typed so far, once per command line, and each completion is
// conditioned on it. There is no global -f: that would also remove the file
// names a Path positional completes.
func fishScript(root *Cmd, nodes []compNode) string {
	var b strings.Builder
	line := func(s string) { b.WriteString(s + "\n") }
	id := ident(root.Name)
	state := "__" + id + "_state"
	at := "__" + id + "_at"
	pos := "__" + id + "_pos"
	nofiles := "__" + id + "_nofiles"
	cache := "__" + id + "_ck"
	vec := "__" + id + "_cv"
	prog := fq(root.Name)
	line("# fish completion for " + root.Name)
	line("# Generated by etcli-go. Load it with: " + root.Name + " completion fish | source")
	line("")
	line("set -e " + cache)
	line("")
	line("# " + state + " sets " + vec + " to the command, the number of positionals")
	line("# typed, 1 after a lone --, and 1 when a flag's value is being typed.")
	line("# The walk runs once per command line, not once per completion.")
	line("function " + state)
	line("    # -x replaces -o, which fish 4 deprecates; older fish lacks -x.")
	line("    set -l words (commandline -xpc 2>/dev/null; or commandline -opc)")
	line("    if set -q " + cache + "; and test \"$" + cache + "\" = \"$words\"")
	line("        return")
	line("    end")
	line("    set -g " + cache + " \"$words\"")
	line("    set -e words[1]")
	line("    set -l node /")
	line("    set -l npos 0")
	line("    set -l dd 0")
	line("    set -l skip 0")
	line("    for w in $words")
	line("        if test $dd = 1")
	line("            if test -n \"$w\"")
	line("                set npos (math $npos + 1)")
	line("            end")
	line("            continue")
	line("        end")
	line("        if test $skip = 1")
	line("            set skip 0")
	line("            continue")
	line("        end")
	line(`        switch "$node|$w"`)
	for _, n := range nodes {
		var pats []string
		for _, f := range n.flags {
			if f.value {
				for _, w := range f.words {
					pats = append(pats, fq(n.key+"|"+w))
				}
			}
		}
		if len(pats) > 0 {
			line("            case " + strings.Join(pats, " "))
			line("                set skip 1")
		}
		for _, t := range n.trans {
			line("            case " + fq(n.key+"|"+t[0]))
			line("                set node " + fq(t[1]))
		}
	}
	line("            case '*|--'")
	line("                set dd 1")
	line("            case '*|' '*|-?*'")
	line("            case '*'")
	line("                set npos (math $npos + 1)")
	line("        end")
	line("    end")
	line("    set -g " + vec + " $node $npos $dd $skip")
	line("end")
	line("")
	line("function " + at)
	line("    " + state)
	line("    test \"$" + vec + "[1]\" = \"$argv[1]\"; and test \"$" + vec + "[3]\" = 0; and test \"$" + vec + "[4]\" = 0")
	line("end")
	line("")
	line("function " + pos)
	line("    " + state)
	line("    test \"$" + vec + "[1]\" = \"$argv[1]\"; and test \"$" + vec + "[2]\" = \"$argv[2]\"; and test \"$" + vec + "[4]\" = 0")
	line("end")
	line("")
	line("# " + nofiles + " is false where file names fit: at a Path positional or")
	line("# in the value of a flag, which its own completion line decides.")
	line("function " + nofiles)
	line("    " + state)
	line("    test \"$" + vec + "[4]\" = 1; and return 1")
	var fileSlots []string
	for _, n := range nodes {
		for i, p := range n.pos {
			if p.file {
				fileSlots = append(fileSlots, fq(fmt.Sprintf("%s|%d", n.key, i)))
			}
		}
	}
	if len(fileSlots) > 0 {
		line("    switch \"$" + vec + "[1]|$" + vec + "[2]\"")
		line("        case " + strings.Join(fileSlots, " "))
		line("            return 1")
		line("    end")
	}
	line("    return 0")
	line("end")
	line("")
	line("complete -c " + prog + " -n " + nofiles + " -f")
	for _, n := range nodes {
		cond := " -n " + fq(at+" "+fq(n.key))
		for _, c := range n.cmds {
			l := "complete -c " + prog + cond + " -a " + fq(c.word)
			if c.desc != "" {
				l += " -d " + fq(c.desc)
			}
			line(l)
		}
		for _, f := range n.flags {
			for _, w := range f.words {
				spec := " -s " + strings.TrimPrefix(w, "-")
				if strings.HasPrefix(w, "--") {
					spec = " -l " + fq(strings.TrimPrefix(w, "--"))
				}
				switch {
				case len(f.choices) > 0:
					spec += " -x -a " + fq(strings.Join(f.choices, " "))
				case f.file:
					spec += " -r -F"
				case f.value:
					spec += " -x"
				}
				if f.desc != "" {
					spec += " -d " + fq(f.desc)
				}
				line("complete -c " + prog + cond + spec)
			}
		}
		for i, p := range n.pos {
			if len(p.values) > 0 {
				line("complete -c " + prog + " -n " + fq(fmt.Sprintf("%s %s %d", pos, fq(n.key), i)) + " -a " + fq(strings.Join(p.values, " ")))
			}
		}
	}
	return b.String()
}
