"""Explicit two-stage handoff between private ledger homes."""

import hashlib
import json
from uuid import UUID, uuid4

import ownership
import store


def identity(db):
    row = db.execute("SELECT value FROM settings WHERE key='home'").fetchone()
    if row:
        return row[0]
    home = str(uuid4())
    db.execute("INSERT INTO settings VALUES ('home',?)", (home,))
    return home


def prepare(db, args):
    home = identity(db)
    destination = str(UUID(args.to))
    if destination == home:
        raise ValueError("destination must be another ledger")
    old = db.execute("SELECT * FROM departures WHERE item=?", (args.item,)).fetchone()
    if old:
        if old["destination"] != destination:
            raise ValueError("work item already transferred to another ledger")
        return json.loads(old["packet"])
    item = store.item(db, args.item)
    ownership.guard(db, args.item, args.holder, args.generation, store.now())
    row = db.execute(
        "SELECT generation FROM claims WHERE item=?", (args.item,)
    ).fetchone()
    generation = row[0] if row else 0
    nonce = str(uuid4())
    db.execute("UPDATE claims SET holder=NULL,expires=NULL WHERE item=?", (args.item,))
    db.execute(
        "INSERT INTO events(time,actor,summary,work_item_id) VALUES(?,?,?,?)",
        (
            store.now(),
            args.holder or "human",
            f"Transferred authority to {destination} ({nonce})",
            args.item,
        ),
    )
    packet = dict(
        version=1,
        receipt=nonce,
        source=home,
        destination=destination,
        generation=generation,
        work_item=item,
        links=[
            dict(r)
            for r in db.execute(
                "SELECT kind,target,added FROM links WHERE work_item_id=? ORDER BY id",
                (args.item,),
            )
        ],
        events=[
            dict(r)
            for r in db.execute(
                """SELECT time,actor,summary,repo,branch,commit_hash
                           FROM events WHERE work_item_id=? ORDER BY id""",
                (args.item,),
            )
        ],
        dependencies=[
            dict(home=r["home"] or home, target=r["target"])
            for r in db.execute(
                "SELECT home,target FROM edges WHERE item=? ORDER BY home,target",
                (args.item,),
            )
        ],
    )
    parent = db.execute(
        "SELECT home,target FROM parents WHERE item=?", (args.item,)
    ).fetchone()
    if parent:
        packet["parent"] = dict(home=parent["home"] or home, target=parent["target"])
    db.execute(
        "INSERT INTO departures VALUES(?,?,?)",
        (args.item, destination, json.dumps(packet)),
    )
    return packet


def accept(db, packet):
    if packet["version"] != 1 or packet["destination"] != identity(db):
        raise ValueError("packet targets a different ledger or protocol")
    receipt = str(UUID(packet["receipt"]))
    source = str(UUID(packet["source"]))
    if source == packet["destination"]:
        raise ValueError("invalid source ledger")
    digest = hashlib.sha256(json.dumps(packet, sort_keys=True).encode()).hexdigest()
    prior = db.execute("SELECT * FROM arrivals WHERE receipt=?", (receipt,)).fetchone()
    if prior:
        if digest != prior["digest"]:
            raise ValueError("receipt was previously accepted with different content")
        return prior["item"]
    original = packet["work_item"]
    for key in ("repos", "prs"):
        values = json.loads(original[key])
        if not isinstance(values, list) or not all(isinstance(v, str) for v in values):
            raise ValueError(f"invalid {key}")
    generation = packet["generation"]
    if type(generation) is not int or generation < 0:
        raise ValueError("invalid source generation")
    ident = db.execute(
        """INSERT INTO work_items(title,status,repos,prs,next_step,created,updated)
        VALUES(:title,:status,:repos,:prs,:next_step,:created,:updated)""",
        original,
    ).lastrowid
    for link in packet["links"]:
        db.execute(
            "INSERT INTO links(work_item_id,kind,target,added) VALUES(?,?,?,?)",
            (ident, link["kind"], link["target"], link["added"]),
        )
    for event in packet["events"]:
        # Preserve the source's event as history even if the commit already
        # appears in this ledger. Never steal the local commit's attribution.
        existing = db.execute(
            "SELECT * FROM events WHERE repo=? AND commit_hash=?",
            (event["repo"], event["commit_hash"]),
        ).fetchone()
        summary = event["summary"]
        sha = event["commit_hash"]
        if existing:
            summary = f"{summary} [source commit {sha}]"
            sha = None
        db.execute(
            """INSERT INTO events(time,actor,summary,repo,branch,commit_hash,work_item_id)
            VALUES(?,?,?,?,?,?,?)""",
            (
                event["time"],
                event["actor"],
                summary,
                event["repo"],
                event["branch"],
                sha,
                ident,
            ),
        )
    if parent := packet.get("parent"):
        home = parent["home"] if parent["home"] != packet["destination"] else ""
        ownership.parent(db, ident, parent["target"], home)
    for edge in packet["dependencies"]:
        home = edge["home"] if edge["home"] != packet["destination"] else ""
        db.execute("INSERT INTO edges VALUES(?,?,?)", (ident, home, edge["target"]))
    db.execute("INSERT INTO claims VALUES(?,?,NULL,NULL)", (ident, generation + 1))
    db.execute("INSERT INTO arrivals VALUES(?,?,?)", (receipt, ident, digest))
    db.execute(
        "INSERT INTO events(time,actor,summary,work_item_id) VALUES(?,?,?,?)",
        (
            store.now(),
            "human",
            f"Accepted authority from {source}#{original['id']} ({receipt})",
            ident,
        ),
    )
    return ident
