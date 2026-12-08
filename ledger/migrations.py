"""SQLx migration catalog shared by the Python ledger and the Zig build."""
from dataclasses import dataclass
from hashlib import sha384
import json
from pathlib import Path
import re
import sqlite3
import time

ROOT = Path(__file__).resolve().parents[1]
BOOTSTRAP = Path(__file__).with_name("sqlx.sql")
NAME = re.compile(r"(\d{4})_([a-z][a-z0-9_]+)\.(up|down)\.sql")


@dataclass(frozen=True)
class Migration:
    version: int
    description: str
    up: str
    down: str

    @property
    def checksum(self):
        return sha384(self.up.encode()).digest()


def catalog(root=None):
    pairs = {}
    for path in sorted((root or ROOT / "migrations").glob("*.sql")):
        match = NAME.fullmatch(path.name)
        if not match:
            raise ValueError(f"invalid migration filename: {path.name}")
        version, name, direction = match.groups()
        group = pairs.setdefault((int(version), name), {})
        sql = path.read_bytes().decode("utf-8")
        if not sql.strip() or "\x00" in sql:
            raise ValueError(f"invalid SQL in {path.name}")
        group[direction] = sql
    result = []
    for (version, name), scripts in sorted(pairs.items()):
        if version != len(result) + 1 or set(scripts) != {"up", "down"}:
            raise ValueError(f"expected contiguous paired migrations at {version}: {name}")
        result.append(Migration(version, name.replace("_", " "), **scripts))
    if not result:
        raise ValueError("missing migrations")
    return result


def execute_script(db, sql):
    # executescript commits the caller's transaction on some Python versions.
    start = 0
    for i, char in enumerate(sql):
        if char == ";" and sqlite3.complete_statement(sql[start:i + 1]):
            db.execute(sql[start:i + 1])
            start = i + 1
    if sql[start:].strip():
        db.execute(sql[start:])


def apply(db):
    from database import check
    version = check(db)
    scripts = catalog()
    db.execute(BOOTSTRAP.read_text())
    applied = db.execute(
        "SELECT version, success, checksum FROM _sqlx_migrations ORDER BY version"
    ).fetchall()
    for index, (number, success, checksum) in enumerate(applied):
        if (index >= len(scripts) or scripts[index].version != number
                or success != 1 or checksum != scripts[index].checksum):
            raise ValueError(f"unrecognized or modified migration {number}")
    legacy = version == 1 and db.execute(
        "SELECT 1 FROM sqlite_schema WHERE type='index' AND name='events_commit'"
    ).fetchone()
    if legacy:
        execute_script(db, (ROOT / "migrations/legacy/workspace_v1.prepare.sql").read_text())
    for migration in scripts[len(applied):]:
        start = time.monotonic_ns()
        execute_script(db, migration.up)
        db.execute("INSERT INTO _sqlx_migrations(version,description,success,checksum,execution_time) "
                   "VALUES(?,?,1,?,?)", (migration.version, migration.description,
                                        migration.checksum, time.monotonic_ns() - start))
    if legacy:
        execute_script(db, (ROOT / "migrations/legacy/workspace_v1.finish.sql").read_text())


def emit():
    print("// Generated from migrations/. Edit the numbered SQL files.")
    print("pub const Migration = struct { version: usize, description: []const u8, "
          "checksum: []const u8, up: [:0]const u8, down: [:0]const u8 };")
    print("pub const bootstrap =", json.dumps(BOOTSTRAP.read_text()), ";")
    legacy = ROOT / "migrations/legacy"
    for phase in ("prepare", "finish"):
        sql = (legacy / f"workspace_v1.{phase}.sql").read_text()
        print(f"pub const legacy_{phase} =", json.dumps(sql), ";")
    # Compare SQLite's stored definitions with the original workspace DDL.
    # Include every user-defined object so a custom trigger cannot be discarded.
    query = ("SELECT group_concat(sql, char(10)) FROM "
             "(SELECT sql FROM sqlite_schema WHERE name NOT GLOB 'sqlite_*' ORDER BY name)")
    with sqlite3.connect(":memory:") as reference:
        reference.executescript((ROOT / "ledger/fixtures/workspace_v1.sql").read_text())
        signature = reference.execute(query).fetchone()[0]
    print("pub const legacy_signature_query =", json.dumps(query), ";")
    print("pub const legacy_signature =", json.dumps(signature), ";")
    print("pub const scripts = [_]Migration{")
    for mig in catalog():
        print("    .{ .version =", mig.version, ", .description =", json.dumps(mig.description),
              ", .checksum =", json.dumps(mig.checksum.hex()), ", .up =", json.dumps(mig.up, ensure_ascii=False),
              ", .down =", json.dumps(mig.down, ensure_ascii=False), "},")
    print("};")


if __name__ == "__main__":
    emit()
