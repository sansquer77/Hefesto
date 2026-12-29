"""Manutenção local do histórico administrativo."""
import argparse
import hashlib
import os
import shutil
import sqlite3
import tempfile
from contextlib import closing
from datetime import datetime, timezone
from pathlib import Path

import governanca as gov


def abrir(path, mode="ro"):
    gov.require(path.is_file() and not path.is_symlink() and path.stat().st_size,
                "base ausente, vazia ou inválida")
    db = sqlite3.connect(path.resolve().as_uri() + "?mode=" + mode, uri=True)
    db.execute("PRAGMA trusted_schema=OFF")
    return db


def verificar(path):
    query = "SELECT name,sql FROM sqlite_master WHERE name IN ('journal','block_UPDATE','block_DELETE') ORDER BY name"
    with closing(abrir(path)) as db, closing(sqlite3.connect(":memory:")) as model:
        gov.schema(model)
        db.execute("BEGIN")
        gov.require(db.execute(query).fetchall() == model.execute(query).fetchall(),
                    "estrutura administrativa incompatível")
        gov.require(db.execute("PRAGMA integrity_check").fetchall() == [("ok",)],
                    "falha de integridade SQLite")
        count, head = 0, gov.ROOT
        for count, (_, head) in enumerate(gov.history(db), 1):
            pass
        return count, head


def sha(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def criar(dest, source=None, expected=None):
    # Publicar somente após validar. link() nunca substitui um arquivo existente.
    for suffix in ("", "-wal", "-shm", "-journal"):
        if os.path.lexists(str(dest) + suffix):
            raise FileExistsError("destino ocupado ou com arquivos SQLite residuais")
    with tempfile.TemporaryDirectory(dir=dest.parent) as folder:
        tmp = Path(folder) / "base"
        if expected is not None:
            gov.require(source.is_file() and not source.is_symlink(), "cópia inválida")
            shutil.copyfile(source, tmp)
            gov.require(sha(tmp) == expected, "SHA-256 divergente")
        else:
            with closing(sqlite3.connect(tmp)) as db:
                if source is None:
                    gov.schema(db)
                else:
                    with closing(abrir(source)) as src:
                        src.backup(db, pages=256)
        tmp.chmod(0o600)
        info = verificar(tmp)
        with tmp.open("rb") as stream:
            os.fsync(stream.fileno())
        os.link(tmp, dest)
        fd = os.open(dest.parent, os.O_DIRECTORY)
        try:
            os.fsync(fd)
        finally:
            os.close(fd)
        return info


def main():
    os.umask(0o077)
    parser = argparse.ArgumentParser()
    parser.add_argument("acao", choices=["iniciar", "verificar", "backup", "restaurar"])
    parser.add_argument("base", type=Path)
    parser.add_argument("destino", type=Path, nargs="?")
    parser.add_argument("--sha256")
    args = parser.parse_args()
    path = args.base
    if bool(args.destino) != (args.acao in ("backup", "restaurar")) or (
            (args.sha256 is not None) != (args.acao == "restaurar")):
        parser.error("backup exige diretório e restaurar exige novo arquivo e --sha256")
    if args.acao == "verificar":
        info = verificar(path)
    elif args.acao == "iniciar":
        info = criar(path)
    else:
        path = args.destino
        if args.acao == "backup":
            path /= datetime.now(timezone.utc).strftime("painel-%Y%m%dT%H%M%S%fZ.sqlite")
        info = criar(path, args.base, args.sha256)
    print(gov.MARK, args.acao, path, "eventos", info[0], "checkpoint", info[1])
    if args.acao == "backup":
        print("SHA-256", sha(path))


if __name__ == "__main__":
    main()
