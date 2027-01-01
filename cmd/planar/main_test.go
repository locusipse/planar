package main

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"

	"github.com/locusipse/etcli-go"
)

func tree() etcli.Cmd { return (&cli{}).root() }

// one is one command line run in this process.
func one(env map[string]string, args ...string) (code int, stdout, stderr string) {
	var out, errs strings.Builder
	lookup := func(name string) (string, bool) { v, ok := env[name]; return v, ok }
	code = run(append([]string{"planar"}, args...), lookup, &out, &errs)
	return code, out.String(), errs.String()
}

func TestTree(t *testing.T) {
	if err := etcli.Check(tree()); err != nil {
		t.Fatal(err)
	}
}

// The guide's table of commands has a row for every registry command.
func TestGuideListsTheRegistryCommands(t *testing.T) {
	guide, err := os.ReadFile("../../docs/guides/registry.md")
	if err != nil {
		t.Fatal(err)
	}
	_, table, _ := strings.Cut(string(guide), "\n## Commands\n")
	table, _, _ = strings.Cut(table, "\nA project's ID")
	for _, command := range (&cli{}).registry() {
		row := "\n| `" + command.Name
		if !strings.Contains(table, row+"`") && !strings.Contains(table, row+" ") {
			t.Errorf("no row for %s", command.Name)
		}
	}
}

// Each command line is one a reader of the help might type.
func TestExamplesParse(t *testing.T) {
	for _, line := range []string{
		"export --out backup.json",
		"history --item 3 --search migration",
		"import backup.json",
		"list --all",
		"migrate up",
		"migrate down",
		"orient --offline --events 5",
		"restore backup.json --previous-home-offline",
		"fact set repo/example/visibility public --source github --observed",
		"fact unset repo/example/visibility --source settings.toml",
		"facts --drift",
		"repo add ../planar",
		"repo remove ../planar",
		"repo list",
		"sync --repo ../planar",
		"blocked-by 4 3",
		"dependencies 4",
		"event Reviewed --item 3 --actor claude",
		"home",
		"link 3 docs/adr/0013.md --kind adr",
		"new Ledger --next write --repo planar --repo other",
		"part-of 4 --parent 3",
		"update 3 --status blocked --next wait",
		"claim 3 --holder claude --seconds 600",
		"renew 3 --holder claude --generation 1",
		"release 3 --holder claude --generation 1 --note handed-off",
		"complete 3 --holder claude --generation 1",
		"attach 3 HEAD --repo ../planar",
		"attribute 3 HEAD --actor claude --next review",
		"record-commit --repo ../planar --commit 571745d --branch main",
		"accept packet.json",
		"transfer 3 --to 7f3c --out packet.json",
		"capture-head",
		"setup-hooks --repo ../planar --dry-run",
		"which ../planar",
		"map",
		"explorer",
		"explorer --port 0 --no-open",
		"config list",
		"config set explorer /bin/page",
		"config check",
		"project tell P1 --folder forma/p1 --name One --repo app=../app --repo lib",
		"project add P1 --folder forma/p1",
		"project update P1 --name One",
		"project show P1",
		"project list",
		"project forget P1",
		"project tell-links P1 --requires P2=3,broken --requires P3=unknown",
		"project repo set P1 app ../app",
		"project repo forget P1 app",
		"workspace add games",
		"workspace rename games engines",
		"workspace put games P1",
		"workspace take P1",
		"workspace remove games",
		"workspace list",
	} {
		args := append([]string{"planar", "--directory", ".ledger"}, strings.Fields(line)...)
		result, err := etcli.Parse(tree(), args)
		if err != nil || result.Help || result.Args == nil {
			t.Errorf("%s: %v", line, err)
		}
	}
}

func TestExitCodesAndText(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct {
		args           []string
		code           int
		stdout, stderr string
	}{
		{[]string{"--version"}, 0, "planar 0.2.1\n", ""},
		{[]string{"list", "--directory", dir, "--database", dir}, 2, "", "error: flag group violation: ledger (mutually_exclusive) [--directory, --database] [in: planar list]\n"},
		// With no ledger named and no environment, there is no home to use.
		{[]string{"list"}, 1, "", "error: planar: InvalidPlanarHome\n"},
		{[]string{"claim", "9", "--holder", "h", "--directory", dir}, 1, "", "error: planar: UnknownWorkItem\n"},
		{[]string{"list", "--json", "--directory", dir}, 0, "{\"work_items\":[]}\n", ""},
	} {
		code, stdout, stderr := one(nil, c.args...)
		if code != c.code || stdout != c.stdout || stderr != c.stderr {
			t.Errorf("%v: %d %q %q", c.args, code, stdout, stderr)
		}
	}
	code, stdout, _ := one(nil, "claim", "--help")
	if code != 0 || !strings.Contains(stdout, "  PLANAR_LEDGER         cli.run fallback for --ledger; parse/dispatch env-unaware\n") {
		t.Errorf("help: %d %q", code, stdout)
	}
	if code, _, stderr := one(map[string]string{"PLANAR_LEDGER": dir}, "list"); code != 0 {
		t.Errorf("PLANAR_LEDGER: %d %q", code, stderr)
	}
}

func TestDigitSeparators(t *testing.T) {
	dir := t.TempDir()
	line := func(text string) (int, string, string) {
		return one(nil, append(strings.Fields(text), "--directory", dir)...)
	}
	if code, _, errs := line("new a --next n"); code != 0 {
		t.Fatal(errs)
	}
	for _, c := range []struct {
		line   string
		code   int
		stderr string
	}{
		{"history --item 1_0", 1, "error: planar: UnknownWorkItem\n"},
		{"history --item=+0__1", 0, ""},
		{"orient --offline --events 4_0", 0, ""},
		{"claim 0_1 --holder h --seconds 1_000", 0, ""},
		{"attach 1_0 1_0 --repo /gone", 1, "error: planar: UnknownWorkItem\n"},
		{"update 1_0 --next 1_0", 1, "error: planar: UnknownWorkItem\n"},
		{"history --search 1_0 --item 0_1", 0, ""},
		{"history --item 1_", 2, "error: invalid value: --item (got 1_)\n"},
		{"history --item +_1", 2, "error: invalid value: --item (got +_1)\n"},
		{"history --item 9223372036854775_808", 2, "error: invalid value: --item (got 9223372036854775_808)\n"},
		{"orient --events 4_294_967_296", 2, "error: invalid value (expected a whole number from 0 to 4294967295): --events (got 4_294_967_296)\n"},
		{"new t --next n --status 1_0", 2, "error: invalid value: --status (got 1_0)\n"},
	} {
		if code, _, errs := line(c.line); code != c.code || errs != c.stderr {
			t.Errorf("%s: %d %q", c.line, code, errs)
		}
	}
	// The value of a text flag keeps its separators.
	if code, out, errs := line("update 0_1 --holder h --generation 0_1 --next 1_0 --json"); code != 0 || !strings.Contains(out, "1") {
		t.Fatalf("update: %d %q %q", code, out, errs)
	}
	if _, out, _ := line("list --json"); !strings.Contains(out, `"next_step":"1_0"`) {
		t.Errorf("list: %q", out)
	}
}

// Every help page and a set of refused command lines match the released
// program named by PLANAR_ORACLE.
func TestCommandLineAsReleased(t *testing.T) {
	oracle := os.Getenv("PLANAR_ORACLE")
	if oracle == "" {
		t.Skip("PLANAR_ORACLE is not set")
	}
	home := t.TempDir()
	var paths [][]string
	var walk func(cmd etcli.Cmd, path []string)
	walk = func(cmd etcli.Cmd, path []string) {
		paths = append(paths, path)
		for _, child := range cmd.Cmds {
			// The released program has no registry.
			if len(path) == 0 && (child.Name == "map" || child.Name == "explorer" || child.Name == "which" || child.Name == "project" || child.Name == "workspace" || child.Name == "config") {
				continue
			}
			walk(child, append(path[:len(path):len(path)], child.Name))
		}
	}
	walk(tree(), nil)
	// None of these reaches a ledger: help, or a command line that does not
	// parse.
	tails := [][]string{
		{"--help"}, {"--bogus"}, {"--jsn"}, {"--json=maybe"}, {"--directory"},
		{"--directory", "a", "--directory", "b"}, {"--directory", "a", "--database", "b"},
		{"1", "2", "3", "4", "5"}, {"x", "--events=-1"},
	}
	for _, path := range paths {
		for _, tail := range tails {
			args := append(path[:len(path):len(path)], tail...)
			command := exec.Command(oracle, args...)
			command.Dir = home
			command.Env = []string{"HOME=" + home}
			var stdout, stderr strings.Builder
			command.Stdout, command.Stderr = &stdout, &stderr
			want := 0
			if err := command.Run(); err != nil {
				var exit *exec.ExitError
				if !errors.As(err, &exit) {
					t.Fatal(err)
				}
				want = exit.ExitCode()
			}
			// The root's help lists the registry and says what the home is.
			if len(path) == 0 && tail[0] == "--help" {
				continue
			}
			code, out, errs := one(nil, args...)
			// The released program required one of the ledger flags, where
			// this one only refuses two.
			out = strings.ReplaceAll(out, "mutually exclusive: --ledger", "exactly one required: --ledger")
			errs = strings.ReplaceAll(errs, "ledger (mutually_exclusive)", "ledger (required_exactly_one)")
			if code != want || out != stdout.String() || errs != stderr.String() {
				t.Errorf("%v\nreleased: %d %q %q\nours:     %d %q %q", args, want, stdout.String(), stderr.String(), code, out, errs)
			}
		}
	}
}

// failing is an output that nothing can be written to.
type failing struct{}

func (failing) Write([]byte) (int, error) { return 0, syscall.EPIPE }

func TestLostOutput(t *testing.T) {
	for _, args := range [][]string{{"--version"}, {"--help"}} {
		var stderr strings.Builder
		none := func(string) (string, bool) { return "", false }
		code := run(append([]string{"planar"}, args...), none, failing{}, &stderr)
		if code != 1 || stderr.String() != "error: WriteFailed\n" {
			t.Errorf("%v: %d %q", args, code, stderr.String())
		}
	}
}
