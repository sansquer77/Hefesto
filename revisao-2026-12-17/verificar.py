"""Sondagens administrativas. Somente arquivos do exercício e banco descartável."""
import base64
import io
import json
import sqlite3
import sys
from contextlib import redirect_stdout
from pathlib import Path
from tempfile import TemporaryDirectory

from docx import Document
from pypdf import PdfReader

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "scripts"))
import painel_web

EXAMPLE = ROOT / "docs/exemplo-manual"


def upload(data, name="teste.md"):
    return {"name": name, "data": base64.b64encode(data).decode()}


def main():
    with TemporaryDirectory() as folder:
        db = Path(folder) / "temporario.sqlite"

        def call(op, body, actor="auditor1"):
            with TemporaryDirectory() as work, redirect_stdout(io.StringIO()):
                return painel_web.action(db, actor, op, body, Path(work))

        manifest = json.loads((EXAMPLE / "manifesto.json").read_bytes())
        roe = upload((EXAMPLE / "roe.md").read_bytes())
        print("Base inexistente", call("listar", {}))
        try:
            call("registrar", dict(manifesto=upload(b"{}"), roe=roe))
        except ValueError:
            print("Primeiro manifesto recusado")
        try:
            print("Listagem seguinte", call("listar", {}))
        except sqlite3.Error as exc:
            print("Erro na listagem", exc)

        call("registrar", dict(manifesto=upload(json.dumps(manifest).encode()), roe=roe))
        other = (EXAMPLE / "relatorio.md").read_bytes().replace(
            b"TREINO-001", b"TREINO-002").replace(b"Data de", b"OUTRO-TESTE Data de")
        body = dict(id=manifest["campanha"], version=1, referencia="DEC", soc="SOC",
                    roe=roe, registro="EXT-1", atestado=True, strategy="Conferência", reports=[upload(other)])
        call("revisar", body, "revisor")
        for op in ("relatorio", "pt"):
            try:
                data = io.BytesIO(call(op, body, "terceiro"))
                if op == "pt":
                    text = " ".join(c.text for t in Document(data).tables for r in t.rows for c in r.cells)
                else:
                    text = " ".join(p.extract_text() for p in PdfReader(data).pages)
                print(op, "incluiu outro trabalho", "OUTRO-TESTE" in text)
            except (ValueError, PermissionError) as exc:
                print(op, "recusado", type(exc).__name__)
        call("revogar", body)
        try:
            doc = Document(io.BytesIO(call("pt", dict(body, reports=[]))))
            text = " ".join(c.text for t in doc.tables for r in t.rows for c in r.cells)
            print("Minuta histórica menciona revogação nas tabelas", "revog" in text.lower())
        except (ValueError, PermissionError) as exc:
            print("Minuta recusada", type(exc).__name__)
        print("Eventos administrativos", len(call("detalhes", body)["history"]))
        unrelated = upload(b"Documento sem correspondencia com a campanha")
        try:
            new = upload(json.dumps(dict(manifest, campanha="OUTRA")).encode())
            call("registrar", dict(manifesto=new, roe=unrelated))
            call("revisar", dict(body, id="OUTRA", roe=unrelated), "revisor")
            print("ROE sem correspondência", call("listar", {})["rows"][0]["state"])
        except (ValueError, PermissionError) as exc:
            print("ROE recusada", type(exc).__name__)


if __name__ == "__main__":
    main()
