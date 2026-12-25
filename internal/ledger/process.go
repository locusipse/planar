package ledger

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strings"
	"time"
)

// run runs a program in the current directory and returns its output without
// the final line breaks. Its error is ErrChildFailed when it ran and failed.
func (e *Env) run(ctx context.Context, argv ...string) (string, []byte, error) {
	command := exec.CommandContext(ctx, argv[0], argv[1:]...)
	command.Dir = e.Cwd
	command.WaitDelay = time.Second
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	err := command.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		err = ErrChildFailed
	}
	return strings.TrimRight(stdout.String(), "\n"), stderr.Bytes(), err
}

// child runs a program that must succeed; a failure prints what it said.
func (e *Env) child(argv ...string) (string, error) {
	out, stderr, err := e.run(context.Background(), argv...)
	if errors.Is(err, ErrChildFailed) {
		e.Stderr.Write(stderr)
	}
	if err != nil {
		return "", err
	}
	return out, nil
}

// probe is child for a question whose failure is an answer: it prints nothing.
func (e *Env) probe(argv ...string) (string, error) {
	out, _, err := e.run(context.Background(), argv...)
	if err != nil {
		return "", err
	}
	return out, nil
}

func (e *Env) git(dir string, args ...string) (string, error) {
	return e.probe(append([]string{"git", "-C", dir}, args...)...)
}

// cloneOf is the clone a checkout belongs to: the directory holding Git's
// common directory, the same for a clone and every worktree made from it. A
// bare repository is its own clone.
func (e *Env) cloneOf(dir string) (string, error) {
	common, err := e.git(dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", err
	}
	if basename(common) == ".git" {
		if parent, ok := dirname(common); ok {
			return parent, nil
		}
	}
	return common, nil
}
