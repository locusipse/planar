# Changelog

All notable changes to etcli-go are recorded here. The format is based on
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project
adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- The core, at parity with etcli-zig: the tree types (`Cmd`, `Flag`,
  `Positional`, `FlagGroup`, `Deprecation`) and `Check`; `Parse` and
  `Dispatch`; typed handlers (`Handle`) filled by reflection; `WriteHelp`;
  `WithEnv`; `Run` and `Main` with `--version`, `--about`, deprecation
  warnings, colour and exit codes; `ParseError` and `FormatError` with
  suggestions; etcli-zig's duration syntax.
- Tests that compare help, error lines and the environment fallback with
  etcli-zig's output, in `testdata/etcli-zig/`.
- A quickstart (`docs/quickstart.md`), eight guides (`docs/guides/`) and the
  examples they copy from (`examples/`), as Go tests whose output is checked.
  A test fails when a Go block or a transcript in the README or `docs/`
  differs from its example.
- Shell completions for bash, zsh and fish: `WriteCompletion`, `Shell` (with
  `Bash`, `Zsh`, `Fish`, `String` and `ParseShell`) and the opt-in
  `Options.Completion`, which makes `Run` add a `completion <shell>` command
  to the root. New exported API, no break. The scripts are etcli-go's own,
  from the tree alone, and are not etcli-zig's; they are pinned in
  `testdata/completion/`, and tests run them in the installed shells.
  They complete commands, flags (with descriptions in zsh and fish), `Choice`
  values, file names for `Path` flags and positionals, `--flag=VALUE`,
  `-fVALUE` and the three words bash splits `--flag=value` into, and stop
  offering flags and commands after `--`. The built-in is a command of the
  tree: it shows in help, its script completes it, an unknown, missing or
  extra shell is etcli-zig's error line (`error: invalid value (expected
  bash, zsh or fish): <shell> (got tcsh)`), and the caller's tree is not
  changed. `WriteCompletion` does not call `Check` and never expands text from
  the tree. The guide installs the scripts for each shell.

  Deliberate differences from etcli-zig, each also in the code (the doc
  comment of `WriteCompletion` and of `Options.Completion`) and in
  `docs/guides/completions.md`:
  - `Options.Completion` is a built-in command instead of a `completion`
    command the program writes itself, as Go has no compile-time generation.
    `WriteCompletion` and `ParseShell` remain for a program that writes its
    own. A root that has a command or alias `completion` keeps it.
  - Aliases of commands are offered and followed; etcli-zig offers none.
  - A `Path` positional completes file names, in its own slot; etcli-zig's
    offers nothing. In bash a `Path` flag steps into folders
    (`compopt -o filenames`) and names with spaces stay whole; fish has no
    global `-f`, which would remove files from a `Path` positional.
  - `--` ends flags and commands: after it only positionals complete.
  - The walk variable is `node`, not `path`, which is tied to `$PATH` in zsh
    and empties it there in etcli-zig's script (an etcli-zig bug to report).
  - Fish reads the line with `commandline -xpc`, falling back to `-opc`, and
    walks it once per command line.
  - There are no completion hints. `Choice` flags complete their choices and
    `Path` flags and positionals complete files, as etcli-zig does for the
    flags; there is no directories-only hint, and a positional of your own has
    no fixed values (only the built-in's shell argument does).
  - No dynamic completion: `cli.Completion.dynamic`, where the script asks the
    program for a flag's values, is not supported; the scripts never run the
    program.
  - No option to include hidden entries (etcli-zig's `scriptWithOptions`):
    `WriteCompletion` takes none, and hidden commands and flags are left out.

### Not yet

- Man pages and the command schema.
