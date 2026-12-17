"""Adaptador exclusivo do laboratório descartável no App Platform."""
import ipaddress
import os
from pathlib import Path
import re
import sqlite3
from contextlib import closing

import painel_web as web


def create_app(folder="/tmp"):
    os.umask(0o077)
    host = os.environ["LAB_DOMAIN"].lower()
    if not re.fullmatch(r"[a-z0-9-]+\.ondigitalocean\.app", host):
        raise ValueError("Configure LAB_DOMAIN com o domínio padrão do aplicativo")
    allowed = {ipaddress.ip_address(x.strip()) for x in os.environ["LAB_IPS"].split(",")}
    users = web.load_users(os.environ["LAB_USERS"].split(";"))
    db = Path(folder) / "hefesto-lab.sqlite"
    if not db.exists():
        web.banco.criar(db)
    web.banco.verificar(db)
    panel = web.Panel(db, users, host)

    def app(env, start):
        def respond(code):
            start(code, [("Content-Length", "0"), ("Cache-Control", "no-store")])
            return [b""]

        if env["PATH_INFO"] == "/healthz" and env["REQUEST_METHOD"] == "GET":
            try:
                with closing(web.banco.abrir(db)) as conn:
                    conn.execute("SELECT seq FROM journal ORDER BY seq DESC LIMIT 1").fetchone()
            except (ValueError, OSError, sqlite3.Error):
                return respond("503 Service Unavailable")
            return respond("200 OK")

        try:
            client = ipaddress.ip_address(env.get("HTTP_DO_CONNECTING_IP", ""))
        except ValueError:
            return respond("403 Forbidden")
        if client not in allowed or env.get("HTTP_X_FORWARDED_PROTO") != "https":
            return respond("403 Forbidden")
        if env["PATH_INFO"].lstrip("/") in ("pt", "conferir"):
            return respond("403 Forbidden")
        return panel(dict(env, REMOTE_ADDR=str(client), **{"wsgi.url_scheme": "https"}), start)

    return app
