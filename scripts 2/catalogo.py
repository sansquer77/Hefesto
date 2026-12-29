"""Importação administrativa offline de snapshots CVE List V5 e CWE XML."""
import argparse
from contextlib import closing, contextmanager
from datetime import datetime, timezone
import hashlib
import zlib
from functools import lru_cache
import json
import os
from pathlib import Path
import re
import sqlite3
import tempfile
from zipfile import ZipFile

from lxml import etree
from governanca import MARK, ReviewError, check, unique

CVE = r"CVE-[0-9]{4}-[0-9]{4,}"
CWE = r"CWE-[1-9][0-9]*"


def sha(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def read_cve(archive):
    for entry in archive.infolist():
        name = Path(entry.filename).name
        if not (name.startswith("CVE-") and name.endswith(".json")):
            continue
        check(entry.file_size <= 16_000_000, "Registro CVE excessivo.")
        record = json.loads(archive.read(entry), object_pairs_hook=unique)
        meta = record["cveMetadata"]
        code, state = meta["cveId"], meta["state"]
        check(record["dataType"] == "CVE_RECORD" and record["dataVersion"].startswith("5.")
              and re.fullmatch(CVE, code) and name == code+".json"
              and state in ("PUBLISHED", "REJECTED"), "Registro CVE incompatível.")
        cna = record["containers"]["cna"]
        descriptions = cna["descriptions" if state == "PUBLISHED" else "rejectedReasons"]
        value = next((d["value"] for d in descriptions if d["lang"] == "en"), descriptions[0]["value"])
        yield code, state, value, zlib.compress(json.dumps(record, ensure_ascii=False, indent=2).encode())


def read_cwe(archive):
    files = [e for e in archive.infolist() if e.filename.lower().endswith(".xml")]
    check(len(files) == 1 and files[0].file_size <= 150_000_000, "Use o ZIP XML integral do CWE.")
    parser = etree.XMLParser(resolve_entities=False, load_dtd=False, no_network=True)
    root = etree.fromstring(archive.read(files[0]), parser)
    check(etree.QName(root).localname == "Weakness_Catalog" and root.get("Version")
          and not root.getroottree().docinfo.doctype, "Catálogo CWE incompatível.")
    return root.get("Version"), root.findall("./{*}Weaknesses/{*}Weakness")


def build(cve, cwe, version, destination, cve_hash, cwe_hash):
    check(sha(cve) == cve_hash and sha(cwe) == cwe_hash, "Hash do pacote divergente.")
    check(re.fullmatch(r"[a-f0-9]{40}", version), "Informe o commit completo da CVE List.")
    with tempfile.TemporaryDirectory(dir=destination.parent) as folder:
        tmp = Path(folder)/"catalog.sqlite"
        with closing(sqlite3.connect(tmp)) as db, ZipFile(cve) as a, ZipFile(cwe) as b:
            db.execute("CREATE TABLE refs(code TEXT PRIMARY KEY, state TEXT NOT NULL, description TEXT NOT NULL, original BLOB NOT NULL)")
            db.execute("CREATE TABLE metadata(cve, cwe, imported, cve_hash, cwe_hash)")
            sql = "INSERT INTO refs VALUES(?,?,?,?)"
            db.executemany(sql, read_cve(a))
            check(db.total_changes, "Nenhum CVE encontrado no snapshot.")
            cwe_version, weaknesses = read_cwe(b)
            check(weaknesses, "Nenhum CWE encontrado.")
            for w in weaknesses:
                code = "CWE-"+w.attrib["ID"]
                check(re.fullmatch(CWE, code), "Identificador CWE inválido.")
                desc = w.find("{*}Description")
                text = w.attrib["Name"] + (" — "+"".join(desc.itertext()) if desc is not None else "")
                db.execute(sql, (code, w.attrib["Status"], text, zlib.compress(etree.tostring(w, encoding="utf-8"))))
            db.execute("INSERT INTO metadata VALUES(?,?,?,?,?)",
                       (version, cwe_version, datetime.now(timezone.utc).isoformat(), cve_hash, cwe_hash))
            db.commit()
            check(db.execute("PRAGMA integrity_check").fetchall() == [("ok",)], "Falha de integridade.")
        tmp.chmod(0o440)
        os.link(tmp, destination)
    return sha(destination)


@lru_cache(maxsize=4)
def verified_hash(file, stamp):
    return sha(file)


@contextmanager
def opened():
    path, expected = os.getenv("HEFESTO_CATALOGO"), os.getenv("HEFESTO_CATALOGO_SHA256")
    if not path and not expected:
        yield None
        return
    try:
        file = Path(path or "")
        check(file.is_absolute() and not file.is_symlink() and file.is_file() and expected,
              "Catálogo ausente ou alterado. Consulte o custodiante.")
        stamp = file.stat()
        check(verified_hash(file, (stamp.st_dev, stamp.st_ino, stamp.st_ctime_ns, stamp.st_size)) == expected,
              "Hash do catálogo divergente. Consulte o custodiante.")
        db = sqlite3.connect(file.as_uri()+"?mode=ro&immutable=1", uri=True)
        with closing(db):
            db.execute("PRAGMA trusted_schema=OFF")
            db.execute("PRAGMA query_only=ON")
            cve, cwe, imported = db.execute("SELECT cve,cwe,imported FROM metadata").fetchone()
            yield db, dict(catalogo_sha256=expected, cve_commit=cve, cwe_versao=cwe,
                           importado_utc=imported, consulta_utc=datetime.now(timezone.utc).isoformat())
    except (OSError, sqlite3.Error) as exc:
        raise ReviewError("Catálogo indisponível. Verifique o arquivo aprovado.") from exc


def lookup(source, code):
    if not source:
        return "Sem catálogo", ""
    row = source[0].execute("SELECT state,description FROM refs WHERE code=?", (code,)).fetchone()
    if not row:
        return "Não localizado nesta versão", ""
    state, text = row
    if state == "REJECTED":
        status = "Rejeitado"
    elif state in ("Deprecated", "Obsolete"):
        status = "Descontinuado"
    elif state in ("PUBLISHED", "Stable", "Draft", "Incomplete"):
        status = "Localizado"
    else:
        status = "Estado não reconhecido"
    return status, " ".join(text.split())[:500]


def search(body):
    kind = body.get("kind")
    query = body.get("query", "")
    page = body.get("page", 1)
    check(kind in ("CVE", "CWE") and isinstance(query, str) and len(query) <= 128
          and type(page) is int and 1 <= page <= 100000, "Consulta inválida.")
    query = query.strip()
    with opened() as source:
        check(source, "Nenhum catálogo instalado. Solicite a importação ao custodiante.")
        db, info = source
        if body.get("detail"):
            code = body["detail"]
            check(isinstance(code, str) and re.fullmatch(CVE if kind=="CVE" else CWE, code),
                  "Identificador inválido.")
            row = db.execute("SELECT original FROM refs WHERE code=?", (code,)).fetchone()
            check(row, "Registro ausente nesta versão.")
            original = zlib.decompress(row[0]).decode()
            if kind == "CVE":
                cna = json.loads(original)["containers"]["cna"]
                sections = [(x["lang"], x["value"]) for x in cna.get("descriptions", cna.get("rejectedReasons", []))]
                for product in cna.get("affected", []):
                    sections.append(("Produto informado", " · ".join(str(product.get(k,"")) for k in ("vendor","product"))))
            else:
                weakness = etree.fromstring(original.encode(), etree.XMLParser(resolve_entities=False, no_network=True))
                sections = [(title, " ".join("".join(node.itertext()).split()))
                            for tag, title in (("Description","Descrição"),("Extended_Description","Descrição ampliada"))
                            for node in weakness.findall("{*}"+tag)]
            return dict(info, original=original, sections=sections)
        sql = "SELECT code,state,substr(description,1,500) FROM refs WHERE code GLOB ?"
        params = [kind+"-*"]
        if re.fullmatch(CVE if kind=="CVE" else CWE, query.upper()):
            sql += " AND code=?"
            params.append(query.upper())
        elif query:
            sql += " AND (instr(code,upper(?)) OR instr(lower(description),lower(?)))"
            params.extend([query, query])
        rows = db.execute(sql+" ORDER BY code DESC LIMIT 21 OFFSET ?", params+[(page-1)*20]).fetchall()
        return dict(info, rows=rows[:20], more=len(rows)>20)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    for arg in ("cve", "cwe", "destination"):
        parser.add_argument(arg, type=Path)
    for arg in ("version", "cve_hash", "cwe_hash"):
        parser.add_argument("--"+arg.replace("_","-"), required=True)
    print(MARK, "SHA-256", build(**vars(parser.parse_args())))

