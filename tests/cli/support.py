"""What the command-line tests share: the program under test and the expected
results kept in `expected/`, which the Python program that the ledger started
as printed for the same commands."""
import json
import os
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[2]
BINARY = Path(os.environ.get("PLANAR_BIN") or ROOT / "go-out" / "planar").resolve()
EXPECTED = Path(__file__).resolve().parent / "expected"

_PATTERNS = (
    (re.compile(r"\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ"), "TIME"),
    (re.compile(r"[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[0-9a-f]{4}-[0-9a-f]{12}"), "UUID"),
    (re.compile(r"\b[0-9a-f]{40}\b"), "SHA"),
)


def normalise(value, root):
    """`value` with the test's folder, times, IDs and commit hashes replaced
    by names, and with the time a document was made left out."""
    if isinstance(value, dict):
        return {k: normalise(v, root) for k, v in value.items() if k not in ("at", "exported")}
    if isinstance(value, list):
        return [normalise(v, root) for v in value]
    if isinstance(value, str):
        for path in (str(Path(root).resolve()), str(root)):
            value = value.replace(path, "ROOT")
        for pattern, name in _PATTERNS:
            value = pattern.sub(name, value)
    return value


def expect(case, name, value, root):
    """Compare `value`, text or a parsed JSON document, with `expected/name`."""
    got = normalise(value, root)
    path = EXPECTED / name
    want = path.read_text(encoding="utf-8")
    case.assertEqual(got, want if name.endswith(".txt") else json.loads(want), name)
