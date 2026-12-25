package ledger

import (
	"context"
	"strings"
	"time"

	"github.com/locusipse/planar/internal/jsontext"
	"github.com/locusipse/planar/internal/store"
)

// ghTimeout bounds each question to GitHub.
const ghTimeout = 10 * time.Second

// OrientOptions are the flags of orient.
type OrientOptions struct {
	Offline, NoScan bool
	Events          uint32
}

// Orient scans the tracked repositories and returns the orient document.
func (e *Env) Orient(at Location, options OrientOptions) (jsontext.Value, error) {
	var text, drift string
	var scanned []scanResult
	at.reads = true
	err := e.with(at, true, func(p Paths, db *store.Ledger) (err error) {
		if !options.NoScan {
			if scanned, err = e.scan(db, nil); err != nil {
				return err
			}
		}
		if drift, err = db.Facts("", true); err != nil {
			return err
		}
		text, err = db.Orient(p.File, options.Events)
		return err
	})
	if err != nil {
		return jsontext.Value{}, err
	}
	document, err := parseDocument(text)
	if err != nil {
		return document, err
	}
	if !options.Offline {
		e.checkPRs(&document)
	}
	problems := document.Get("problems")
	for _, result := range scanned {
		if result.failure != "" {
			problems.Items = append(problems.Items, problem(jsontext.Value{}, "scan", "cannot scan "+result.clone+": "+result.failure))
		}
	}
	drifting, err := parseDocument(drift)
	if err != nil {
		return document, err
	}
	document.Set("drift", drifting)
	return document, nil
}

func problem(item jsontext.Value, kind, detail string) jsontext.Value {
	return jsontext.NewObject(
		jsontext.Member{Key: "item", Value: item},
		jsontext.Member{Key: "kind", Value: jsontext.NewString(kind)},
		jsontext.Member{Key: "detail", Value: jsontext.NewString(detail)},
	)
}

func (e *Env) gh(args ...string) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), ghTimeout)
	defer cancel()
	out, _, err := e.run(ctx, append([]string{"gh"}, args...)...)
	return strings.TrimRight(out, "\r\n"), err == nil
}

// checkPRs adds a problem for each open item whose GitHub pull request is
// merged or closed, when gh is signed in.
func (e *Env) checkPRs(document *jsontext.Value) {
	if _, ok := e.gh("auth", "status"); !ok {
		return
	}
	document.Set("pr_check", jsontext.NewBool(true))
	problems := document.Get("problems")
	for _, item := range document.Get("work_items").Items {
		for _, pr := range item.Get("prs").Items {
			if !strings.HasPrefix(pr.Text, "https://github.com/") {
				continue
			}
			state, ok := e.gh("pr", "view", pr.Text, "--json", "state", "--jq", ".state")
			if !ok || (state != "MERGED" && state != "CLOSED") {
				continue
			}
			end := strings.ToLower(state)
			problems.Items = append(problems.Items, problem(*item.Get("id"), "pr-"+end,
				pr.Text+" is "+end+" but the work item is "+item.Get("status").Text))
		}
	}
}
