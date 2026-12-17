"""Registro administrativo offline. Nunca inicia uma campanha."""
import argparse
import hashlib
import ipaddress
import json
import os
import re
import sqlite3
import sys
from contextlib import closing
from datetime import datetime, timezone
from pathlib import Path

MARK = "GASIC|Hefesto"
ROOT = "0" * 64


class ReviewError(ValueError):
    """Mensagem administrativa sem dados do documento."""


def check(ok, message):
    if not ok:
        raise ReviewError(message)


NOTICE = "Autorização externa não verificada. Execução bloqueada."


def require(ok, message):
    if not ok:
        raise ValueError(message)


def unique(pairs):
    require(len(dict(pairs)) == len(pairs), "campo duplicado")
    return dict(pairs)


def token(value):
    require(isinstance(value, str) and re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9._/-]{0,95}", value)
            and not value.lower().startswith("sk-"), "identificador inválido")


def parse_time(value):
    return datetime.strptime(value, "%Y-%m-%dT%H:%M:%SZ").replace(tzinfo=timezone.utc)


def validate(m):
    fields = "campanha empresa responsavel versao roe inicio fim ativos exclusoes infraestrutura ia"
    require(isinstance(m, dict) and set(m) - {"evidencias"} == set(fields.split()), "campos da campanha")
    for key in ("campanha", "responsavel", "roe"):
        token(m[key])
    require(isinstance(m["empresa"], str) and m["empresa"].strip()
            and m["empresa"].isprintable(), "empresa")
    require(type(m["versao"]) is int and m["versao"] > 0, "versão")
    require(parse_time(m["inicio"]) < parse_time(m["fim"]), "janela inválida")
    seen = set()
    for key in ("ativos", "exclusoes", "infraestrutura"):
        require(isinstance(m[key], list), key)
        for item in m[key]:
            require(isinstance(item, str) and "%" not in item, "endereço inválido")
            try:
                name = str(ipaddress.ip_address(item))
            except ValueError:
                name = item.lower().rstrip(".")
                require(key != "infraestrutura" and len(name) <= 253
                        and re.search("[a-z]", name) and all(
                            re.fullmatch("[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?", part)
                            for part in name.split(".")), "nome ou IP inválido")
            require(name not in seen, "endereço duplicado ou conflitante")
            seen.add(name)
    require(m["ativos"], "escopo vazio")
    supports = m.get("evidencias", [])
    require(isinstance(supports, list) and len(supports) <= 30, "lista de evidências inválida")
    hashes = set()
    for item in supports:
        require(isinstance(item, dict) and set(item) in ({"tarefa", "sha256"},
                {"tarefa", "sha256", "conciliacao"}), "campos de evidência")
        token(item["tarefa"])
        if "conciliacao" in item:
            token(item["conciliacao"])
        sha = item["sha256"]
        require(isinstance(sha, str) and re.fullmatch("[a-f0-9]{64}", sha)
                and sha not in hashes, "SHA-256 inválido ou repetido")
        hashes.add(sha)
    ia = m["ia"]
    if ia is None:
        return
    labels = "provedor modelo provedor_final homologacao classe_dados".split()
    numbers = ["retencao_dias", "limite_centavos_brl"]
    require(isinstance(ia, dict) and set(ia) == set(labels + numbers), "campos de IA")
    for key in labels:
        token(ia[key])
    for key in numbers:
        require(type(ia[key]) is int and ia[key] >= 0, key)


def digest(data):
    return hashlib.sha256(data).hexdigest()


def read_file(path, limit):
    require(path.is_file() and not path.is_symlink(), "arquivo local necessário")
    with path.open("rb") as f:
        data = f.read(limit + 1)
    require(data.strip() and len(data) <= limit, "arquivo vazio ou grande demais")
    return data


def history(db):
    head = ROOT
    for i, (seq, payload, checksum) in enumerate(db.execute(
            "SELECT seq,payload,checksum FROM journal ORDER BY seq"), 1):
        head = digest((head + "\n" + payload).encode())
        require(i == seq and checksum == head, "cadeia administrativa inválida")
        yield json.loads(payload), head


def compare_roe(raw, m):
    """Exige um único espelho estruturado na ROE, inclusive no fluxo CLI."""
    try:
        if raw.startswith(b"PK"):
            from zipfile import ZipFile
            from io import BytesIO
            from docx import Document
            with ZipFile(BytesIO(raw)) as z:
                require(sum(i.file_size for i in z.infolist()) < 32000000, "tamanho")
            doc = Document(BytesIO(raw))
            lines = [p.text for p in doc.paragraphs]
            lines.extend(p.text for t in doc.tables for r in t.rows for c in r.cells for p in c.paragraphs)
        else:
            lines = raw.decode("utf-8-sig").splitlines()
        prefix = "Manifesto Hefesto — "
        matches = [line.strip()[len(prefix):] for line in lines if line.strip().startswith(prefix)]
        check(len(matches) == 1, "A ROE exige uma única linha Manifesto Hefesto — JSON.")
        mirror = json.loads(matches[0], object_pairs_hook=unique)
        validate(mirror)
        different = sorted(key for key in set(m) | set(mirror) if m.get(key) != mirror.get(key))
        check(not different, "Campos divergentes entre ROE e manifesto — " + ", ".join(different))
        return mirror
    except ReviewError:
        raise
    except Exception as exc:
        raise ReviewError("ROE ilegível ou manifesto incorporado inválido.") from exc


def canonical_hash(m):
    return digest(json.dumps(m, sort_keys=True, separators=(",", ":"), ensure_ascii=False).encode())


def registration(a):
    m = json.loads(read_file(a.manifesto, 65536).decode(), object_pairs_hook=unique)
    validate(m)
    raw = read_file(a.documento, 16 * 1024 * 1024)
    compare_roe(raw, m)
    return dict(manifesto=m, campanha=m["campanha"], versao=m["versao"],
                roe_sha256=digest(raw), manifesto_sha256=canonical_hash(m))


def schema(db):
    db.execute("CREATE TABLE IF NOT EXISTS journal("
               "seq INTEGER PRIMARY KEY, payload TEXT NOT NULL, checksum TEXT NOT NULL)")
    for op in ("UPDATE", "DELETE"):
        db.execute(f"CREATE TRIGGER IF NOT EXISTS block_{op} BEFORE {op} ON journal "
                   "BEGIN SELECT RAISE(ABORT,'somente inclusao'); END")


def execute(db, a):
    db.execute("PRAGMA trusted_schema=OFF")
    if a.action == "registrar":
        schema(db)
    db.execute("BEGIN" if a.action == "relatorio" else "BEGIN IMMEDIATE")
    records = list(history(db))
    head = records[-1][1] if records else ROOT
    if a.action == "relatorio":
        if a.checkpoint:
            require(any(h == a.checkpoint for _, h in records), "checkpoint ausente")
        print("# Governança ·", MARK, "\n\n**Execução bloqueada** · referências declaradas, sem validação externa.\n")
        for event, checksum in records:
            data = event.copy()
            m = data.pop("manifesto", None)
            if m:
                data["janela_utc"] = [m["inicio"], m["fim"]]
                data["quantidades"] = {k: len(m[k]) for k in ("ativos", "exclusoes", "infraestrutura")}
                data["ia"] = m["ia"]
            print("    " + json.dumps(data, ensure_ascii=True))
        print("\nEventos", len(records), "· SHA-256", head)
        return

    token(a.autor)
    event = dict(origem=MARK, utc=datetime.now(timezone.utc).isoformat(),
                 autor=a.autor, acao=a.action)
    if a.action == "registrar":
        event.update(registration(a))
        m = event["manifesto"]
        claimed = {item["sha256"] for item in m.get("evidencias", [])}
        for other, _ in records:
            if other["acao"] == "registrar" and other["campanha"] != m["campanha"]:
                check(not any(item["sha256"] in claimed for item in
                              other["manifesto"].get("evidencias", [])),
                      "Evidência já vinculada a outra campanha.")
    else:
        event.update(campanha=a.campanha, versao=a.versao)
    prior = [e for e, _ in records if e["campanha"] == event["campanha"]]
    last = prior[-1] if prior else None
    if a.action == "registrar":
        require(m["versao"] == (last["versao"] + 1 if last else 1), "versão fora de sequência")
        require(all(e.get("roe_sha256") != event["roe_sha256"] for e in prior),
                "ROE já cadastrada, emitir nova versão")
    else:
        require(last and last["versao"] == a.versao and last["acao"] != "revogar",
                "versão inexistente, superada ou revogada")
        token(a.referencia)
        event.update(referencia=a.referencia, roe_sha256=last["roe_sha256"])
        if a.action == "revisar":
            check(last["acao"] == "registrar" and a.autor.casefold() not in
                    (last["autor"].casefold(), last["manifesto"]["responsavel"].casefold()),
                    "exige revisor distinto e versão pendente")
            token(a.soc)
            require(a.hash == last["roe_sha256"], "hash da ROE divergente")
            require(datetime.now(timezone.utc) < parse_time(last["manifesto"]["fim"]), "ROE vencida")
            check(a.atestado is True, "Confirme a conferência humana do registro independente.")
            token(a.registro)
            check(a.registro.casefold() not in (a.soc.casefold(), a.referencia.casefold()), "Informe a referência independente da autorização.")
            check(last.get("manifesto_sha256") == canonical_hash(last["manifesto"]),
                  "Versão legada. Registre nova versão com ROE estruturada.")
            event.update(soc=a.soc, registro=a.registro, atestado=True,
                         manifesto_sha256=last["manifesto_sha256"], verificacao_externa=False)
    payload = json.dumps(event, sort_keys=True)
    checksum = digest((head + "\n" + payload).encode())
    db.execute("INSERT INTO journal(payload,checksum) VALUES(?,?)", (payload, checksum))
    db.commit()
    print(MARK, a.action, "· execução bloqueada · ROE", event["roe_sha256"], "· checkpoint", checksum)


def main():
    if sys.argv[1:2] == ["espelho"]:
        helper = argparse.ArgumentParser(description="Preparar a linha da ROE antes da assinatura.")
        helper.add_argument("manifesto", type=Path)
        m = json.loads(read_file(helper.parse_args(sys.argv[2:]).manifesto, 65536).decode(), object_pairs_hook=unique)
        validate(m)
        print("Manifesto Hefesto — " + json.dumps(m, separators=(",", ":"), ensure_ascii=False))
        return
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("banco", type=Path)
    commands = p.add_subparsers(dest="action", required=True)
    for action in ("registrar", "revisar", "revogar", "relatorio"):
        cmd = commands.add_parser(action)
        if action == "relatorio":
            cmd.add_argument("--checkpoint")
            continue
        cmd.add_argument("--autor", required=True)
        if action == "registrar":
            cmd.add_argument("manifesto", type=Path)
            cmd.add_argument("documento", type=Path)
        else:
            cmd.add_argument("campanha")
            cmd.add_argument("versao", type=int)
            cmd.add_argument("--referencia", required=True)
            if action == "revisar":
                cmd.add_argument("--soc", required=True)
                cmd.add_argument("--hash", required=True)
                cmd.add_argument("--registro", required=True)
                cmd.add_argument("--atestado", action="store_true", required=True,
                                 help="Conferi assinatura, escopo, janela e evidências no registro independente")
    a = p.parse_args()
    os.umask(0o077)
    require(not a.banco.is_symlink(), "atalho inválido")
    mode = {"registrar": "rwc", "relatorio": "ro"}.get(a.action, "rw")
    with closing(sqlite3.connect(a.banco.resolve().as_uri() + "?mode=" + mode, uri=True)) as db:
        execute(db, a)


if __name__ == "__main__":
    try:
        main()
    except (OSError, sqlite3.Error, ValueError, TypeError, KeyError, RecursionError):
        sys.exit(MARK + " · falha de validação ou integridade. Confira os campos, versão e registros.")

