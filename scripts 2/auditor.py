"""Leitor da trilha de eventos do Hefesto."""
import argparse
import hashlib
import json
import sqlite3
import sys
import time
from contextlib import closing
from datetime import datetime, timezone
from pathlib import Path

MARK = "GASIC|Hefesto"
GENESIS = "0" * 64
FIELDS = ("recorded_at", "agent_key", "task_id", "tool_use_id", "tool", "phase", "status", "is_error")


def reader(path):
    db = sqlite3.connect(path.resolve(strict=True).as_uri() + "?mode=ro", uri=True)
    db.execute("PRAGMA query_only=ON")
    db.execute("PRAGMA trusted_schema=OFF")
    return db


def verified(db, after=0, head=GENESIS):
    rows = db.execute(
        "SELECT id,event_json,previous_hash,event_hash FROM audit_events "
        "WHERE id >= ? ORDER BY id", (after,))
    if after:
        last = next(rows, None)
        if not last or last[0] != after or last[3] != head:
            raise ValueError("checkpoint")
        if hashlib.sha256((last[2] + "\n" + last[1]).encode()).hexdigest() != head:
            raise ValueError("checkpoint")
    for index, raw, previous, digest in rows:
        expected = hashlib.sha256((head + "\n" + raw).encode()).hexdigest()
        if previous != head or digest != expected or index != after + 1:
            raise ValueError("integridade")
        event = json.loads(raw)
        if not isinstance(event, dict):
            raise ValueError("evento")
        values = {key: event.get(key) for key in FIELDS}
        if any(isinstance(v, (dict, list, float)) for v in values.values()):
            raise ValueError("metadados")
        yield index, digest, values
        head, after = digest, index


def events(db, after=0, head=GENESIS):
    for index, digest, values in verified(db, after, head):
        yield index, digest, json.dumps(values, ensure_ascii=True)


def run(db, watch, checkpoint=None):
    count, head = 0, GENESIS
    print("# Hefesto — eventos de ações ·", MARK, flush=True)
    print("\nCobertura limitada à trilha local. Sem atestado externo.\n")
    while True:
        matched = checkpoint is None
        for count, head, line in events(db, count, head):
            matched = matched or head == checkpoint
            print(f"    {MARK} {count} {line}", flush=watch)
        if not matched:
            raise ValueError("checkpoint ausente")
        checkpoint = None  # subsequent polls anchor to the last observed record
        now = datetime.now(timezone.utc).isoformat()
        print(f"\n{MARK} · {now} · {count} eventos · SHA-256 {head}\n", flush=True)
        if not watch:
            return
        time.sleep(2)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("ledger", type=Path)
    parser.add_argument("--watch", action="store_true", help="acompanhar a cada 2 segundos")
    parser.add_argument("--checkpoint", help="hash de evento guardado fora da trilha")
    args = parser.parse_args()
    try:
        with closing(reader(args.ledger)) as connection:
            run(connection, args.watch, args.checkpoint)
    except KeyboardInterrupt:
        if not args.watch:
            sys.exit(130)
    except (OSError, sqlite3.Error, ValueError, TypeError, RecursionError):
        sys.exit(MARK + " ALERTA — falha de leitura ou integridade. Descarte o relatório parcial.")
