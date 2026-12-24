package ledger

import _ "embed"

// setupScript checks or installs the post-commit hook without replacing one.
//
//go:embed setup.sh
var setupScript string

// SetupHooks installs in repo a hook that runs the executable at exe with
// capture-head for this ledger, or with dryRun only checks that it can. It
// returns the line to print.
func (e *Env) SetupHooks(at Location, repo, exe string, dryRun bool) (string, error) {
	p, err := e.Paths(at)
	if err != nil {
		return "", err
	}
	if !p.Standard {
		return "", ErrNonstandardHookDatabase
	}
	preview := "no"
	if dryRun {
		preview = "yes"
	}
	real, err := realPath(exe)
	if err != nil {
		return "", err
	}
	return e.child("/bin/sh", "-c", setupScript, "planar", repo, real, p.Dir, preview)
}
