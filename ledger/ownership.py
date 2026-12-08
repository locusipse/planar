"""Claim and dependency operations within a locked ledger transaction."""

from datetime import datetime, timedelta, timezone

import snapshot
import store


def require_home(db, item):
    row = db.execute(
        "SELECT destination FROM departures WHERE item=?", (item,)
    ).fetchone()
    if row:
        raise ValueError(f"work item authority transferred to {row[0]}")


def guard(db, item, holder, generation, at):
    if item is None:
        return
    require_home(db, item)
    row = db.execute("SELECT * FROM claims WHERE item=?", (item,)).fetchone()
    live = row and row["holder"] and row["expires"] > at
    if live and (row["holder"], row["generation"]) == (holder, generation):
        return
    if live or holder is not None or generation is not None:
        raise ValueError("a live claim with matching holder and generation is required")


def transition(db, args, clock=None):
    require_home(db, args.item)
    item = store.item(db, args.item)
    clock = clock or datetime.now(timezone.utc)
    at = snapshot.stamp(clock)
    if not args.holder.strip():
        raise ValueError("holder must be nonempty")
    row = db.execute("SELECT * FROM claims WHERE item=?", (args.item,)).fetchone()
    if args.command == "claim":
        if item["status"] == "done" or (row and row["holder"] and row["expires"] > at):
            raise ValueError("work item is completed or already held")
        generation = row["generation"] + 1 if row else 1
    else:
        guard(db, args.item, args.holder, args.generation, at)
        generation = args.generation
    expires = None
    holder = None
    if args.command in ("claim", "renew"):
        if not 1 <= args.seconds <= 31536000:
            raise ValueError("lease duration must be between one second and one year")
        expires = snapshot.stamp(clock + timedelta(seconds=args.seconds))
        holder = args.holder
    db.execute(
        """INSERT INTO claims(item,generation,holder,expires) VALUES(?,?,?,?)
        ON CONFLICT(item) DO UPDATE SET generation=excluded.generation,
        holder=excluded.holder,expires=excluded.expires""",
        (args.item, generation, holder, expires),
    )
    status = "done" if args.command == "complete" else item["status"]
    note = getattr(args, "note", None)
    db.execute(
        "UPDATE work_items SET status=?,next_step=?,updated=? WHERE id=?",
        (status, note or item["next_step"], at, args.item),
    )
    summary = f"{args.command} generation {generation}"
    if note:
        summary += f": {note}"
    db.execute(
        "INSERT INTO events(time,actor,summary,work_item_id) VALUES(?,?,?,?)",
        (at, args.holder, summary, args.item),
    )
    return dict(item=args.item, generation=generation, holder=holder, expires=expires)


def dependencies(db, ident):
    store.item(db, ident)
    return [
        dict(row)
        for row in db.execute(
            """WITH RECURSIVE dependencies(home,target) AS (
        SELECT home,target FROM edges WHERE item=?
        UNION
        SELECT e.home,e.target FROM edges e JOIN dependencies d ON d.home='' AND d.target=e.item
    ) SELECT home,target FROM dependencies ORDER BY home,target""",
            (ident,),
        )
    ]


def edge(db, args):
    store.item(db, args.item)
    if not args.home:
        store.item(db, args.target)
        if args.item == args.target or any(
            not ref["home"] and ref["target"] == args.item
            for ref in dependencies(db, args.target)
        ):
            raise ValueError("dependency would create a cycle")
    db.execute(
        "INSERT OR IGNORE INTO edges(item,home,target) VALUES(?,?,?)",
        (args.item, args.home, args.target),
    )
    return dependencies(db, args.item)


def parent(db, ident, target, home=""):
    """Set the part-of relation while the caller holds the write transaction."""
    store.item(db, ident)
    if target is None:
        db.execute("DELETE FROM parents WHERE item=?", (ident,))
        return
    if not home:
        store.item(db, target)
        cycle = db.execute(
            """WITH RECURSIVE ancestors(id) AS (
            SELECT ? UNION SELECT p.target FROM parents p JOIN ancestors a ON a.id=p.item
            WHERE p.home=''
        ) SELECT 1 FROM ancestors WHERE id=?""",
            (target, ident),
        ).fetchone()
        if cycle:
            raise ValueError("parent would create a cycle")
    db.execute(
        """INSERT INTO parents(item,home,target) VALUES(?,?,?)
        ON CONFLICT(item) DO UPDATE SET home=excluded.home,target=excluded.target""",
        (ident, home, target),
    )
