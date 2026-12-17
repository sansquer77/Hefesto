"""Consultas de campanhas para o painel web."""
from collections import Counter
import unicodedata

import banco_painel
from contextlib import closing
from datetime import datetime, timezone

import governanca as gov


def group(dbpath, compact=False):
    groups = {}
    with closing(banco_painel.abrir(dbpath)) as db:
        for e, sha in gov.history(db):
            key = (e["campanha"], e["versao"])
            if compact and "manifesto" in e:
                e["manifesto"] = {k: e["manifesto"][k] for k in ("responsavel", "empresa", "inicio", "fim")}
            groups.setdefault(key, []).append((e, sha))
    return groups


def status(records):
    e = records[-1][0]
    if e["acao"] == "revogar":
        return "Revogada"
    if gov.parse_time(records[0][0]["manifesto"]["fim"]) <= datetime.now(timezone.utc):
        return "Vencida"
    if e["acao"] == "revisar":
        return "Conferida" if e.get("atestado") else "Legada"
    return "Pendente" if e.get("manifesto_sha256") else "Legada"


def page(rows, body):
    """Filtrar o histórico inteiro antes de paginar ou confirmar o PDF."""

    def normalized(text):
        return "".join(c for c in unicodedata.normalize("NFD", text.casefold())
                       if not unicodedata.combining(c))

    size, number = body.get("size", 25), body.get("page", 1)
    gov.check(type(size) is int and size in (10, 25, 50, 100)
              and type(number) is int and number > 0, "Paginação inválida.")
    fields = [body.get(k, "") for k in ("query", "owner", "state", "start", "end")]
    gov.check(all(isinstance(f, str) and len(f) <= 256 for f in fields), "Filtro inválido.")
    query, owner, state, start, end = fields
    gov.check(not (start and end and start > end), "Intervalo de datas inválido.")
    query = normalized(query.strip())
    matches, owners, counts = [], set(), Counter()
    for r in rows:
        owners.add(r["owner"])
        if r["state"] != "Superada":
            counts[r["state"]] += 1
        if ((state and state != r["state"]) or (owner and owner != r["owner"])
                or (start and start > r["end"][:10]) or (end and end < r["start"][:10])):
            continue
        if query and query not in normalized(" ".join(r[k] for k in ("id", "company", "creator", "owner"))):
            continue
        matches.append(r)
    pages = max(1, (len(matches) + size - 1) // size)
    number = min(number, pages)
    offset = (number - 1) * size
    return dict(rows=matches[offset:offset+size], total=len(rows), matched=len(matches),
                page=number, pages=pages, counts=counts, owners=sorted(owners)), matches
