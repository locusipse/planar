"""Query a version-one workspace ledger JSON export without modifying it."""

import argparse
from datetime import datetime, timedelta, timezone
import json
from pathlib import Path
import subprocess
import sys
from urllib.parse import urlsplit


def read_snapshot(path):
    with path.open(encoding="utf-8") as stream:
        data = json.load(stream)
    return decode_snapshot(data)


def checked_rows(data, table, text_fields, timestamps):
    rows = data[table]
    if not isinstance(rows, list):
        raise ValueError(f"{table} must be an array")
    seen = set()
    for row in rows:
        ident = row["id"]
        if type(ident) is not int or ident < 1 or ident in seen:
            raise ValueError(f"invalid or duplicate ID in {table}")
        seen.add(ident)
        for key in text_fields:
            if not isinstance(row[key], str):
                raise ValueError(f"invalid {table}.{key} for ID {ident}")
        for key in timestamps:
            value = row[key]
            parsed = datetime.fromisoformat(value)
            if parsed.tzinfo is None or stamp(parsed.astimezone(timezone.utc)) != value:
                raise ValueError(
                    f"expected UTC timestamp in {table}.{key} for ID {ident}"
                )
    return rows


def decode_snapshot(data):
    if type(data["schema_version"]) is not int or data["schema_version"] != 1:
        raise ValueError("expected workspace export schema version 1")
    items = {}
    for record in checked_rows(
        data, "work_items", ("title", "next_step"), ("created", "updated")
    ):
        item = dict(record)
        for key in ("repos", "prs"):
            item[key] = json.loads(item[key])
            if not isinstance(item[key], list) or not all(
                isinstance(x, str) for x in item[key]
            ):
                raise ValueError(f"invalid {key} for item {item['id']}")
        if item["status"] not in ("active", "blocked", "done"):
            raise ValueError(f"invalid status for item {item['id']}")
        item["links"] = []
        items[item["id"]] = item
    links = checked_rows(data, "links", ("kind", "target"), ("added",))
    for link in sorted(links, key=lambda row: row["id"]):
        if type(link["work_item_id"]) is not int or link["work_item_id"] not in items:
            raise ValueError(f"unknown item for link {link['id']}")
        items[link["work_item_id"]]["links"].append(
            {k: link[k] for k in ("kind", "target", "added")}
        )
    rows = checked_rows(data, "events", ("actor", "summary"), ("time",))
    events = sorted(rows, key=lambda row: (row["time"], row["id"]), reverse=True)
    for event in events:
        for key in ("repo", "branch", "commit_hash"):
            if event[key] is not None and not isinstance(event[key], str):
                raise ValueError(f"invalid events.{key} for event {event['id']}")
        ident = event["work_item_id"]
        if ident is not None and (type(ident) is not int or ident not in items):
            raise ValueError(f"unknown item for event {event['id']}")
    return items, events


def gh(*args):
    try:
        result = subprocess.run(
            ["gh", *args], capture_output=True, text=True, timeout=5
        )
    except (OSError, subprocess.TimeoutExpired):
        return None
    return result.stdout.strip() if result.returncode == 0 else None


def stamp(value):
    return value.isoformat(timespec="seconds").replace("+00:00", "Z")


def orient(items, events, at, limit, check_prs, path):
    active = [i for i in items.values() if i["status"] != "done"]
    active.sort(key=lambda i: i["updated"], reverse=True)
    active.sort(key=lambda i: i["status"])
    problems = []
    for item in active:
        age = at - datetime.fromisoformat(item["updated"])
        if age >= timedelta(days=3):
            problems.append(
                dict(
                    item=item["id"],
                    kind="stale",
                    detail=f"unchanged for {age.days} days (since {item['updated']})",
                )
            )
    if check_prs:
        for item in active:
            for url in item["prs"]:
                parsed = urlsplit(url)
                if parsed.scheme != "https" or parsed.netloc != "github.com":
                    continue
                state = gh("pr", "view", url, "--json", "state", "--jq", ".state")
                if state in ("MERGED", "CLOSED"):
                    problems.append(
                        dict(
                            item=item["id"],
                            kind=f"pr-{state.lower()}",
                            detail=f"{url} is {state.lower()} but the work item is {item['status']}",
                        )
                    )
    cutoff = stamp(at - timedelta(days=1))
    unclaimed = [
        e
        for e in events
        if e["actor"] == "unclaimed" and e["commit_hash"] and e["time"] >= cutoff
    ]
    return dict(
        at=stamp(at),
        database=str(path),
        pr_check=check_prs,
        work_items=active,
        problems=problems,
        unclaimed_commits=unclaimed,
        events=events[:limit],
    )


def print_item(item):
    print(f"#{item['id']} [{item['status']}] {item['title']}")
    print(f"  Updated {item['updated']}  Next: {item['next_step']}")
    for repo in item["repos"]:
        print(f"  Repository: {repo}")
    for pr in item["prs"]:
        print(f"  PR: {pr}")


def print_event(event):
    context = [event[key] for key in ("repo", "branch", "commit_hash") if event[key]]
    if event["work_item_id"] is not None:
        context.append(f"#{event['work_item_id']}")
    print(event["time"], event["actor"], *context, event["summary"])


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--snapshot", type=Path, required=True)
    parser.add_argument("--json", action="store_true")
    commands = parser.add_subparsers(dest="command", required=True)
    view = commands.add_parser("orient")
    view.add_argument("--events", type=int, default=10)
    view.add_argument(
        "--offline", action="store_true", help="skip live pull request checks"
    )
    history = commands.add_parser("history")
    history.add_argument("--item", type=int)
    history.add_argument("--unattached", action="store_true")
    args = parser.parse_args()
    try:
        items, events = read_snapshot(args.snapshot)
        if args.command == "orient":
            if args.events < 0:
                parser.error("--events must be nonnegative")
            check = not args.offline and gh("auth", "status") is not None
            result = orient(
                items,
                events,
                datetime.now(timezone.utc),
                args.events,
                check,
                args.snapshot,
            )
            if not args.json:
                print("In flight")
                for item in result["work_items"]:
                    print_item(item)
                print(
                    "Problems" if check else "Problems (pull request states unchecked)"
                )
                for issue in result["problems"]:
                    print(f"#{issue['item']} {issue['detail']}")
                print("Unclaimed commits of the last day")
                for event in result["unclaimed_commits"]:
                    print_event(event)
                print("Recent events")
                for event in result["events"]:
                    print_event(event)
        else:
            if args.item is not None and args.unattached:
                parser.error("choose either --item or --unattached")
            if args.item is not None and args.item not in items:
                parser.error(f"unknown item {args.item}")
            selected = list(items.values()) if args.item is None else [items[args.item]]
            if args.unattached:
                selected = []
            if args.unattached or args.item is not None:
                events = [e for e in events if e["work_item_id"] == args.item]
            result = dict(work_items=selected, events=events)
            if not args.json:
                for item in selected:
                    print_item(item)
                    for link in item["links"]:
                        print(f"  {link['kind']}: {link['target']}")
                for event in events:
                    print_event(event)
        if args.json:
            print(json.dumps(result, indent=2))
    except (OSError, ValueError, TypeError, KeyError, AttributeError) as exc:
        parser.exit(1, f"snapshot: {exc}\n")


if __name__ == "__main__":
    main()
