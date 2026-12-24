// Package view prints command results: as one line of JSON, or as text for
// people.
package view

import (
	"fmt"
	"io"
	"strconv"

	"github.com/locusipse/planar/internal/jsontext"
)

// Result prints the JSON result of a work command: verbatim with asJSON;
// otherwise a string as text, an object indented, and nothing for null.
func Result(w io.Writer, asJSON bool, result string) error {
	if !asJSON && result == "null" {
		return nil
	}
	v, err := jsontext.Parse([]byte(result))
	if err != nil {
		return err
	}
	if !asJSON {
		switch v.Kind {
		case jsontext.String:
			result = v.Text
		case jsontext.Object:
			result = string(jsontext.AppendIndented(nil, v))
		}
	}
	_, err = fmt.Fprintln(w, result)
	return err
}

// Path prints the path of a file or directory, as a JSON string with asJSON.
func Path(w io.Writer, asJSON bool, path string) error {
	if asJSON {
		path = string(jsontext.AppendString(nil, path, false))
	}
	_, err := fmt.Fprintln(w, path)
	return err
}

// Document prints a list, history, orient, facts or repository document.
func Document(w io.Writer, asJSON bool, document jsontext.Value) error {
	var out []byte
	if asJSON {
		out = append(jsontext.Append(nil, document), '\n')
	} else {
		out = show(document)
	}
	_, err := w.Write(out)
	return err
}

// text is a member as it is printed: a string's text or an integer.
func text(v jsontext.Value, key string) string {
	m := v.Get(key)
	switch {
	case m == nil:
		return ""
	case m.Kind == jsontext.Int:
		return strconv.FormatInt(m.Int, 10)
	}
	return m.Text
}

func items(v jsontext.Value, key string) []jsontext.Value {
	if m := v.Get(key); m != nil {
		return m.Items
	}
	return nil
}

func truth(v jsontext.Value, key string) bool {
	m := v.Get(key)
	return m != nil && m.Bool
}

type page []byte

func (p *page) line(format string, args ...any) { *p = append(fmt.Appendf(*p, format, args...), '\n') }

func (p *page) fact(v jsontext.Value) {
	drift := ""
	if truth(v, "drift") {
		drift = " (drift)"
	}
	p.line("%s%s", text(v, "key"), drift)
	for _, source := range items(v, "sources") {
		how := "declared"
		if truth(source, "observed") {
			how = "observed"
		}
		p.line("  %s (%s): %s (set %s)", text(source, "source"), how, text(source, "value"), text(source, "set"))
	}
}

func (p *page) event(v jsontext.Value) {
	line := text(v, "time") + " " + text(v, "actor")
	for _, key := range []string{"repo", "branch", "commit_hash"} {
		if value := text(v, key); value != "" {
			line += " " + value
		}
	}
	if item := v.Get("work_item_id"); item != nil && item.Kind == jsontext.Int {
		line += " #" + text(v, "work_item_id")
	}
	p.line("%s %s", line, text(v, "summary"))
}

func (p *page) repository(v jsontext.Value) {
	if v.Get("recorded") != nil {
		switch {
		case v.Get("error").Kind == jsontext.String:
			p.line("%s: %s", text(v, "clone"), text(v, "error"))
		case truth(v, "baseline"):
			p.line("%s: baseline", text(v, "clone"))
		default:
			p.line("%s: %s recorded", text(v, "clone"), text(v, "recorded"))
		}
		return
	}
	scanned := "never"
	if v.Get("scanned").Kind == jsontext.String {
		scanned = text(v, "scanned")
	}
	p.line("%s (added %s, scanned %s)", text(v, "clone"), text(v, "added"), scanned)
}

func (p *page) item(v jsontext.Value) {
	p.line("#%s [%s] %s\n  Updated %s  Next: %s", text(v, "id"), text(v, "status"), text(v, "title"), text(v, "updated"), text(v, "next_step"))
	for _, repo := range items(v, "repos") {
		p.line("  Repository: %s", repo.Text)
	}
	for _, pr := range items(v, "prs") {
		p.line("  PR: %s", pr.Text)
	}
	if parent := v.Get("part_of"); parent != nil {
		p.line("  Part of %s#%s", text(*parent, "home"), text(*parent, "target"))
	}
	if to := v.Get("transferred_to"); to != nil {
		p.line("  Transferred to %s", to.Text)
	}
	if claim := v.Get("claim"); claim != nil {
		p.line("  Held by %s until %s", text(*claim, "holder"), text(*claim, "expires"))
	}
	for _, edge := range items(v, "blocked_by") {
		p.line("  Blocked by %s#%s", text(edge, "home"), text(edge, "target"))
	}
	for _, link := range items(v, "links") {
		p.line("  %s: %s", text(link, "kind"), text(link, "target"))
	}
}

func show(root jsontext.Value) []byte {
	var p page
	if facts := root.Get("facts"); facts != nil {
		for _, fact := range facts.Items {
			p.fact(fact)
		}
		return p
	}
	if repositories := root.Get("repositories"); repositories != nil {
		for _, repository := range repositories.Items {
			p.repository(repository)
		}
		return p
	}
	for _, item := range items(root, "work_items") {
		p.item(item)
	}
	if root.Get("problems") != nil {
		if truth(root, "pr_check") {
			p.line("Problems")
		} else {
			p.line("Problems (pull request states unchecked)")
		}
		for _, problem := range items(root, "problems") {
			if item := problem.Get("item"); item.Kind == jsontext.Int {
				p.line("#%s %s", text(problem, "item"), text(problem, "detail"))
			} else {
				p.line("%s", text(problem, "detail"))
			}
		}
		p.line("Unclaimed commits of the last day")
		for _, event := range items(root, "unclaimed_commits") {
			p.event(event)
		}
		p.line("Drift")
		for _, fact := range items(root, "drift") {
			p.fact(fact)
		}
	}
	if root.Get("events") == nil {
		return p
	}
	p.line("Events")
	for _, event := range items(root, "events") {
		p.event(event)
	}
	return p
}
