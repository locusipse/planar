package etcli

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"time"
	"unicode"
)

// Handler is a command's handler together with the type of the struct that
// holds its values. Make one with Handle. The zero value is no handler.
type Handler struct {
	args reflect.Type
	call func(ctx context.Context, args any) error
}

// Handle makes the handler of a command from a function of its values. T is a
// struct of the program's with one exported field per flag visible at the
// command and per positional, and a []string field for Rest when it is set;
// Check reports a struct that does not match the command.
//
// A field is named from the flag's long name without --, or the positional's
// name, in Go's exported form: each part between hyphens or underscores is
// capitalised and the separators are dropped (--dry-run gives DryRun, task-id
// gives TaskId). A field tagged `etcli:"--task-id"` (a flag's long name) or
// `etcli:"task-id"` (a positional's name or the value of Rest) binds that
// flag or positional under another Go name; a tag wins over the name.
//
// The field types are:
//
//	Flag with List               []string
//	Flag with Count             int
//	Flag with Default or Required   the kind's type T
//	other Flag                   *T
//	Positional with Default or required   the kind's type T
//	optional Positional          *T
//	Rest                         []string
//
// where T is bool, string, int64, float64 or time.Duration for the kinds Bool,
// String (also Path and Choice), Int, Float and Duration.
func Handle[T any](fn func(ctx context.Context, args *T) error) Handler {
	h := Handler{args: reflect.TypeOf((*T)(nil)).Elem()}
	if fn != nil {
		h.call = func(ctx context.Context, args any) error {
			return fn(ctx, args.(*T))
		}
	}
	return h
}

// isSet reports whether the command can run a handler.
func (h Handler) isSet() bool { return h.call != nil }

// declared reports whether the command has a handler, set or not.
func (h Handler) declared() bool { return h.args != nil }

// exportName turns a flag or positional name into a Go field name: the
// leading dashes are dropped, each part between hyphens or underscores is
// capitalised, and the separators are dropped.
func exportName(name string) string {
	name = strings.TrimLeft(name, "-")
	var b strings.Builder
	upper := true
	for _, r := range name {
		if r == '-' || r == '_' {
			upper = true
			continue
		}
		if upper {
			r = unicode.ToUpper(r)
			upper = false
		}
		b.WriteRune(r)
	}
	return b.String()
}

// scalarType is the Go type of one value of a kind.
func scalarType(k Kind) reflect.Type {
	switch k {
	case Bool:
		return reflect.TypeOf(false)
	case Int:
		return reflect.TypeOf(int64(0))
	case Float:
		return reflect.TypeOf(float64(0))
	case Duration:
		return reflect.TypeOf(time.Duration(0))
	}
	return reflect.TypeOf("")
}

var stringsType = reflect.TypeOf([]string(nil))

type targetKind int

const (
	targetFlag targetKind = iota
	targetPositional
	targetRest
)

// target is one value a handler's struct receives: a flag, a positional or
// the rest of the positional tokens.
type target struct {
	kind  targetKind
	index int    // into the leaf's flags or positionals
	key   string // what a tag names: the long name, the name, or the Rest value
	name  string // the Go field name
	typ   reflect.Type
	label string // for messages
}

// targets lists what a handler of the command receives, in the order of
// etcli-zig's args struct: flags (inherited first), positionals, rest.
func targets(flags []Flag, cmd *Cmd) []target {
	var out []target
	for i := range flags {
		f := &flags[i]
		t := target{kind: targetFlag, index: i, key: f.Long, name: exportName(f.Long), label: "flag " + f.Long}
		switch {
		case f.List:
			t.typ = stringsType
		case f.Count:
			t.typ = reflect.TypeOf(int(0))
		case f.Required || f.Default != nil:
			t.typ = scalarType(f.Kind)
		default:
			t.typ = reflect.PointerTo(scalarType(f.Kind))
		}
		out = append(out, t)
	}
	for i := range cmd.Positionals {
		p := &cmd.Positionals[i]
		t := target{kind: targetPositional, index: i, key: p.Name, name: exportName(p.Name), label: "positional " + p.Name}
		if !p.Optional || p.Default != nil {
			t.typ = scalarType(p.Kind)
		} else {
			t.typ = reflect.PointerTo(scalarType(p.Kind))
		}
		out = append(out, t)
	}
	if cmd.Rest != "" {
		out = append(out, target{kind: targetRest, key: cmd.Rest, name: exportName(cmd.Rest), typ: stringsType, label: "rest " + cmd.Rest})
	}
	return out
}

// field is one exported field of a handler's struct.
type field struct {
	index  int
	name   string
	tag    string
	hasTag bool
	typ    reflect.Type
}

func structFields(t reflect.Type) []field {
	var out []field
	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		if !sf.IsExported() {
			continue
		}
		tag, has := sf.Tag.Lookup("etcli")
		out = append(out, field{index: i, name: sf.Name, tag: tag, hasTag: has, typ: sf.Type})
	}
	return out
}

// binding says which field receives each target: bound[i] is the field index
// for targets[i], or -1.
type binding struct {
	targets []target
	bound   []int
	defects []string
}

// bind matches a handler's struct to the targets of its command. A tagged
// field is bound by its tag alone and an untagged field by its name. The
// defects are the mismatches Check reports.
func bind(args reflect.Type, ts []target) binding {
	b := binding{targets: ts, bound: make([]int, len(ts))}
	for i := range b.bound {
		b.bound[i] = -1
	}
	if args.Kind() != reflect.Struct {
		b.defects = append(b.defects, fmt.Sprintf("handler type %s is not a struct", args))
		return b
	}
	fields := structFields(args)
	for _, f := range fields {
		if !f.hasTag {
			continue
		}
		named := false
		for _, t := range ts {
			if t.key == f.tag {
				named = true
				break
			}
		}
		if !named {
			b.defects = append(b.defects, fmt.Sprintf("field %s: tag etcli:%q names no flag or positional of this command", f.name, f.tag))
		}
	}
	for i, t := range ts {
		var found []field
		for _, f := range fields {
			if (f.hasTag && f.tag == t.key) || (!f.hasTag && f.name == t.name) {
				found = append(found, f)
			}
		}
		switch {
		case len(found) == 0:
			b.defects = append(b.defects, fmt.Sprintf("%s has no field; want %s of type %s", t.label, t.name, t.typ))
		case len(found) > 1:
			names := make([]string, len(found))
			for k, f := range found {
				names[k] = f.name
			}
			b.defects = append(b.defects, fmt.Sprintf("fields %s are all bound to %s", strings.Join(names, ", "), t.label))
		default:
			f := found[0]
			b.bound[i] = f.index
			if f.typ != t.typ {
				b.defects = append(b.defects, fmt.Sprintf("field %s has type %s; %s wants %s", f.name, f.typ, t.label, t.typ))
			}
		}
	}
	return b
}

// values are what a successful leaf parse read, before they reach a struct.
type values struct {
	flags      []flagValue
	positional []any // nil when absent
	rest       []string
}

// flagValue is one flag's value.
type flagValue struct {
	set   bool
	value any // bool, string, int64, float64 or time.Duration
	list  []string
	count int
}

// newArgs makes the struct for a leaf with a handler and fills it from what
// the parse read. A field whose type is not the one the tree calls for is
// left at its zero value; Check reports it.
func newArgs(h Handler, flags []Flag, cmd *Cmd, v *values) any {
	ptr := reflect.New(h.args)
	if h.args.Kind() != reflect.Struct {
		return ptr.Interface()
	}
	b := bind(h.args, targets(flags, cmd))
	st := ptr.Elem()
	for i, t := range b.targets {
		if b.bound[i] < 0 {
			continue
		}
		dst := st.Field(b.bound[i])
		if dst.Type() != t.typ {
			continue
		}
		switch t.kind {
		case targetRest:
			if len(v.rest) > 0 {
				dst.Set(reflect.ValueOf(append([]string(nil), v.rest...)))
			}
		case targetFlag:
			f := &flags[t.index]
			fv := v.flags[t.index]
			switch {
			case f.List:
				if len(fv.list) > 0 {
					dst.Set(reflect.ValueOf(append([]string(nil), fv.list...)))
				}
			case f.Count:
				dst.SetInt(int64(fv.count))
			default:
				val := fv.value
				if !fv.set {
					val = f.Default
				}
				setScalar(dst, scalarType(f.Kind), val)
			}
		case targetPositional:
			p := &cmd.Positionals[t.index]
			val := v.positional[t.index]
			if val == nil {
				val = p.Default
			}
			setScalar(dst, scalarType(p.Kind), val)
		}
	}
	return ptr.Interface()
}

// setScalar stores val in dst, which is the scalar type or a pointer to it.
// A nil val, or one of another type, leaves dst at its zero value.
func setScalar(dst reflect.Value, scalar reflect.Type, val any) {
	if val == nil {
		return
	}
	rv := reflect.ValueOf(val)
	if rv.Type() != scalar {
		return
	}
	if dst.Kind() == reflect.Pointer {
		p := reflect.New(scalar)
		p.Elem().Set(rv)
		dst.Set(p)
		return
	}
	dst.Set(rv)
}
