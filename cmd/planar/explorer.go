// planar explorer: runs Planar's web page, the separate program planar-explorer,
// which reads the map from this planar. It opens no ledger.

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/locusipse/planar/internal/settings"
)

const (
	// explorerProgram is the page's program, and explorerVariable names another.
	explorerProgram  = "planar-explorer"
	explorerVariable = "PLANAR_EXPLORER"
	// explorerPlanar tells the page which planar to ask.
	explorerPlanar = "PLANAR_EXPLORER_PLANAR"
)

type explorerArgs struct {
	Ledger, Directory, Database *string
	Json, NoOpen                bool
	Port                        *string
}

// An explorerError says why the page's program cannot be run.
type explorerError struct{ why string }

func (e *explorerError) Error() string { return "ExplorerUnavailable" }

// findExplorer is the program PLANAR_EXPLORER names, else the one the explorer
// setting of the home names, else the installed default, else the
// planar-explorer beside this planar, else the one on PATH. Beside a planar started through a
// link is beside the real file first, then beside the link: macOS gives the
// link's path where Linux gives the file's.
func (c *cli) findExplorer(self string) (string, error) {
	if named, _ := c.env.Lookup(explorerVariable); named != "" {
		found, err := exec.LookPath(named)
		if err != nil {
			return "", &explorerError{explorerVariable + " names " + safe(named) + ", which is not a program that can be run"}
		}
		return found, nil
	}
	// With no home there is no settings file to read.
	if home, err := c.env.Home(); err == nil {
		set, err := settings.Settings{Home: home, Lookup: c.env.Lookup}.Value(settings.Explorer)
		if err != nil {
			return "", &explorerError{safe(err.Error())}
		}
		if set != "" {
			return set, nil
		}
	}
	// What installed planar may name the page. The file overrides it.
	if named, _ := c.env.Lookup(settings.InstalledExplorer); named != "" {
		found, err := exec.LookPath(named)
		if err != nil {
			return "", &explorerError{settings.InstalledExplorer + " names " + safe(named) + ", which is not a program that can be run"}
		}
		return found, nil
	}
	beside := []string{self}
	if real, err := filepath.EvalSymlinks(self); err == nil {
		beside = []string{real, self}
	}
	for _, planar := range beside {
		if found, err := exec.LookPath(filepath.Join(filepath.Dir(planar), explorerProgram)); err == nil {
			return found, nil
		}
	}
	// One found only through a relative folder of PATH is not run.
	if found, err := exec.LookPath(explorerProgram); err == nil {
		return found, nil
	}
	return "", &explorerError{"the web page is not installed: there is no " + explorerProgram + " beside planar or on PATH. " +
		"Install that program (it needs Node.js 22 or later) in one of these places, or set " + explorerVariable + " to it, or name it with planar config set explorer PATH"}
}

// explore replaces planar with the page's program, so that the terminal, the
// signals and the exit code are the program's own. It returns only on failure.
func (c *cli) explore(a *explorerArgs) (answer, error) {
	self, err := os.Executable()
	if err != nil {
		return answer{}, err
	}
	program, err := c.findExplorer(self)
	if err != nil {
		return answer{}, err
	}
	argv := []string{program}
	if a.Port != nil {
		argv = append(argv, "--port", *a.Port)
	}
	if a.NoOpen {
		argv = append(argv, "--no-open")
	}
	environ := os.Environ()
	if named, _ := c.env.Lookup(explorerPlanar); named == "" {
		environ = slices.DeleteFunc(environ, func(v string) bool { return strings.HasPrefix(v, explorerPlanar+"=") })
		environ = append(environ, explorerPlanar+"="+self)
	}
	// The page gets the umask planar was started with: planar's own keeps its
	// files private.
	if startUmask >= 0 {
		defer syscall.Umask(syscall.Umask(startUmask))
	}
	err = syscall.Exec(program, argv, environ)
	return answer{}, &explorerError{safe(program) + " could not be started: " + err.Error()}
}
