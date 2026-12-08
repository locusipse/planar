"""Recognize Planar's database before any schema change."""

# SQLite's application ID field. Existing workspace and early Planar files
# predate the marker, so validate their stored table shapes on first open.
APPLICATION_ID = 0x504C4E52
COLUMNS = {
    "work_items": "id title status repos prs next_step created updated",
    "events": "id time repo branch commit_hash actor summary work_item_id",
    "links": "id work_item_id kind target added",
    "captured_commits": "repo commit_hash branch summary time",
}


def check(db):
    version = db.execute("PRAGMA user_version").fetchone()[0]
    if version not in (0, 1, 2):
        raise ValueError(f"unsupported ledger database version {version}")
    marker = db.execute("PRAGMA application_id").fetchone()[0]
    if marker == APPLICATION_ID:
        return version
    if marker:
        raise ValueError("database belongs to another application")
    tables = {
        row[0]
        for row in db.execute(
            "SELECT name FROM sqlite_schema WHERE type='table' AND name NOT GLOB 'sqlite_*'"
        )
    }
    if version == 0:
        if tables - {"captured_commits"}:
            raise ValueError("unrecognized database; choose an empty ledger location")
    elif not {"work_items", "events", "links"}.issubset(tables):
        raise ValueError("unrecognized workspace ledger schema")
    for table, expected in COLUMNS.items():
        if table in tables:
            actual = {row[1] for row in db.execute(f"PRAGMA table_info({table})")}
            if actual != set(expected.split()):
                raise ValueError(f"unsupported columns in {table}")
    return version
