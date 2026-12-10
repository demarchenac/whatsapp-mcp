"""Small JSON CLI for idempotent agent handoffs."""

import argparse
import json
import logging
from pathlib import Path

from rh.inbox.config import load_config
from rh.inbox.prompts import research_prompt
from rh.inbox.service import collect, deliver, notify, run
from rh.inbox.storage import attach, claim, complete, open_store, seed_existing


def handle_inbox(args: argparse.Namespace) -> int:
    config = load_config()
    if args.inbox_command == "run":
        logging.basicConfig(level=logging.INFO, format="%(levelname)s %(message)s")
        run(config)
        return 0
    if args.inbox_command == "scan":
        result = collect(config)
        if args.notify:
            result["notified"] = notify(config)
        print(json.dumps(result))
        return 0
    if args.inbox_command == "deliver":
        print(json.dumps({"sent": deliver(config)}))
        return 0
    with open_store(config.state_dir) as database:
        return handle_store_command(args, config, database)


def handle_store_command(args, config, database) -> int:
    command = args.inbox_command
    result = None
    if command == "claim":
        result = claim(database)
    if command == "seed":
        result = {"seeded": seed_existing(database, json.loads(Path(args.file).read_text()))}
    if command == "status":
        result = {
            "items": dict(
                database.execute("SELECT state,COUNT(*) FROM items GROUP BY state").fetchall()
            ),
            "outbox": dict(
                database.execute("SELECT state,COUNT(*) FROM outbox GROUP BY state").fetchall()
            ),
        }
    if command in {"attach", "started", "reuse", "fail", "prompt", "complete"}:
        row = database.execute("SELECT * FROM items WHERE key=?", (args.key,)).fetchone()
        if row is None:
            raise ValueError("Unknown research key")
        item = dict(row)
        if command == "attach":
            attach(database, args.key, args.thread_id, args.thread_link)
        if command == "started":
            if not item["thread_id"]:
                raise ValueError("Research must have a thread before starting")
            database.execute(
                "UPDATE items SET state='running',lease_until=NULL "
                "WHERE key=? AND state IN ('created','dispatching')",
                (args.key,),
            )
        if command == "reuse":
            if not item["thread_id"]:
                raise ValueError("Existing research must have a thread")
            database.execute(
                "UPDATE items SET state='existing',lease_until=NULL WHERE key=?", (args.key,)
            )
        if command == "fail":
            database.execute(
                "UPDATE items SET state='blocked',error=?,lease_until=NULL WHERE key=?",
                (args.reason[:300], args.key),
            )
        if command == "prompt":
            print(research_prompt(config, item))
            return 0
        if command == "complete":
            complete(database, args.key, json.loads(Path(args.result).read_text()), config.hub_root)
    print(json.dumps(result, ensure_ascii=False))
    return 0


def register_parser(commands):
    parser = commands.add_parser("inbox", help="durable WhatsApp link inbox")
    parser.set_defaults(handler=handle_inbox)
    actions = parser.add_subparsers(dest="inbox_command", required=True)
    for name in ["run", "claim", "status", "deliver"]:
        actions.add_parser(name)
    scan = actions.add_parser("scan")
    scan.add_argument("--notify", action="store_true")
    seed = actions.add_parser("seed")
    seed.add_argument("file")
    for name in ["attach", "started", "reuse", "fail", "prompt", "complete"]:
        action = actions.add_parser(name)
        action.add_argument("key")
        if name == "attach":
            action.add_argument("--thread-id", required=True)
            action.add_argument("--thread-link", required=True)
        if name == "complete":
            action.add_argument("--result", required=True)
        if name == "fail":
            action.add_argument("--reason", required=True)
