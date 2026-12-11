"""Shared fixtures for the planar plugin's model-free tests.

Implements TS-8 and TS-11 of proposal 0003 (P-55): finds the plugin, reads
the CLI lines out of its Markdown, builds a scratch ledger and repository,
and runs the Planar CLI the way references/cli.md says a skill does.
"""

import os
from pathlib import Path
import re
import shlex
import shutil
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[2]
PLUGIN = ROOT / os.environ.get("PLANAR_PLUGIN_DIR", "plugins/planar")
FENCE = re.compile(r"^[ \t]*```(\S*)[ \t]*(.*)$")
PLACEHOLDER = re.compile(r"<([A-Z][A-Z_]*)>")


def planar_bin() -> str:
    """The CLI under test: PLANAR_BIN, which make plugin-test sets."""
    path = os.environ.get("PLANAR_BIN", "")
    if not path or not Path(path).is_file():
        raise RuntimeError("set PLANAR_BIN to a built planar executable (make plugin-test does)")
    return path


def markdown_files() -> list[Path]:
    """The skills and references, the files a skill runs commands from."""
    return sorted(PLUGIN.glob("skills/*/SKILL.md")) + sorted(PLUGIN.glob("references/*.md"))


def fenced_blocks(path: Path) -> list[tuple[str, str, list[str]]]:
    """Each fenced block of a Markdown file as (language, rest of the info string, lines)."""
    blocks, current = [], None
    for line in path.read_text().splitlines():
        match = FENCE.match(line)
        if current is None and match:
            current = (match.group(1), match.group(2), [])
        elif current is not None and line.lstrip().startswith("```"):
            blocks.append(current)
            current = None
        elif current is not None:
            current[2].append(line)
    return blocks


def cli_lines() -> list[tuple[Path, str]]:
    """Every line starting with planar in an sh block of a skill or reference."""
    return [
        (path, line.strip())
        for path in markdown_files()
        for lang, _info, lines in fenced_blocks(path)
        if lang == "sh"
        for line in lines
        if line.strip().startswith("planar ")
    ]


def run(ledger: Path, args: list[str], cwd: Path | None = None) -> subprocess.CompletedProcess:
    """Run the CLI as a skill does: executable, --json, the command, with the
    ledger in PLANAR_LEDGER."""
    return subprocess.run(
        [planar_bin(), "--json", *args],
        capture_output=True, text=True, cwd=cwd, check=False,
        env={**os.environ, "PLANAR_LEDGER": str(ledger)},
    )


def git(repo: Path, *args: str) -> str:
    env = {**os.environ, "GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.invalid",
           "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.invalid"}
    out = subprocess.run(["git", "-C", str(repo), *args], capture_output=True, text=True, env=env, check=True)
    return out.stdout.strip()


class Fixture:
    """A scratch ledger with item 1 and one recorded commit, a repository, and a second home."""

    def __init__(self) -> None:
        self.tmp = Path(tempfile.mkdtemp(prefix="ledger-plugin-"))
        self.repo = self.tmp / "repo"
        self.repo.mkdir()
        git(self.repo, "init", "-q", "-b", "main")
        git(self.repo, "commit", "-q", "--allow-empty", "-m", "first commit")
        self.commit = git(self.repo, "rev-parse", "HEAD")
        self.ledger = self.tmp / "ledger"
        self.ledger.mkdir()
        self.other = self.tmp / "other"
        self.other.mkdir()
        for args in (["new", "Fixture item", "--next", "review"],
                     ["record-commit", "--repo", str(self.repo), "--commit", self.commit,
                      "--branch", "main", "--subject", "first commit"]):
            result = run(self.ledger, args)
            if result.returncode != 0:
                raise RuntimeError(f"fixture: {args}: {result.stderr}")
        self.home = run(self.other, ["home"]).stdout.strip().strip('"')

    def copy(self) -> Path:
        """A fresh copy of the ledger, so one line's writes never reach the next."""
        dest = Path(tempfile.mkdtemp(dir=self.tmp)) / "ledger"
        shutil.copytree(self.ledger, dest)
        return dest

    def values(self) -> dict[str, str]:
        """A value of the right kind for each placeholder name the skills use."""
        return {
            "ITEM": "1", "PARENT": "1", "ACTOR": "claude", "COMMIT": self.commit, "REPO": str(self.repo),
            "BRANCH": "main", "SUBJECT": "first commit", "TITLE": "A title", "STEP": "a step",
            "NOTE": "a note", "STATUS": "blocked", "KIND": "pr",
            "URL": "https://github.com/locusipse/planar/pull/1", "TARGET": "docs/a.md",
            "TEXT": "fixture", "N": "5", "HOME": self.home,
            "FILE": str(self.tmp / "packet.json"), "PACKET": str(self.tmp / "packet.json"),
        }

    def fill(self, line: str) -> list[str]:
        """The line's arguments after planar, with each <NAME> filled in."""
        values = self.values()
        unknown = sorted({m for m in PLACEHOLDER.findall(line) if m not in values})
        if unknown:
            raise KeyError(f"no fixture value for {', '.join(unknown)} in: {line}")
        return shlex.split(PLACEHOLDER.sub(lambda m: shlex.quote(values[m.group(1)]), line))[1:]

    def close(self) -> None:
        shutil.rmtree(self.tmp, ignore_errors=True)
