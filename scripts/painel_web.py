"""Aplicação WSGI do painel administrativo, sem dependência do servidor operacional."""
import base64
import getpass
import hashlib
import ipaddress
import json
import logging
import os
import re
import secrets
import sys
import tempfile
import threading
import time
from contextlib import closing
from datetime import datetime, timezone
from http.cookies import SimpleCookie
from pathlib import Path
from types import SimpleNamespace

import banco_painel as banco
import documentos as docs
import classificacoes
import calculadora
import catalogo
import governanca as gov
from monitor import Monitor
from campanhas import group, status, page

MAX_BODY = 32 * 1024 * 1024
COOKIE = "__Host-hefesto"
STATIC = Path(__file__).parent / "painel_web"
FILES = {"/favicon.ico": ("favicon.ico", "image/x-icon"),
         "/hefesto.gif": ("hefesto.gif", "image/gif"),
         "/hefesto.jpg": ("hefesto.jpg", "image/jpeg"),
         "/": ("index.html", "text/html"), "/painel.css": ("painel.css", "text/css"),
         "/painel.js": ("painel.js", "text/javascript")}


def address():
    ip = ipaddress.ip_address(os.getenv("HEFESTO_PANEL_IP", "127.0.0.1"))
    port = int(os.getenv("HEFESTO_PANEL_PORT", "8443"))
    gov.require(not (ip.is_unspecified or ip.is_multicast or getattr(ip, "ipv4_mapped", None))
                and 1 <= port <= 65535, "IP ou porta inválida")
    host = f"[{ip}]" if ip.version == 6 else str(ip)
    return f"{host}:{port}"


def make_user(user):
    gov.require(re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}", user), "usuário inválido")
    password = getpass.getpass("Senha local (mínimo 16 caracteres): ")
    gov.require(len(password) >= 16 and password == getpass.getpass("Confirme: "), "senha inválida")
    salt = secrets.token_bytes(16)
    key = hashlib.pbkdf2_hmac("sha256", password.encode(), salt, 600000)
    print(user, salt.hex(), key.hex(), sep=":")


def unpack(item, limit):
    data = base64.b64decode(item["data"], validate=True)
    gov.require(0 < len(data) <= limit, "tamanho inválido")
    return data


def action(db_path, user, op, body, tmp):
    if op == "catalogo":
        return catalogo.search(body)
    if op == "manifesto":
        try:
            manifest = json.loads(unpack(body["manifesto"], 65536).decode("utf-8-sig"),
                                  object_pairs_hook=gov.unique)
        except (ValueError, KeyError, TypeError) as exc:
            raise gov.ReviewError("Use JSON UTF-8 válido, sem campos repetidos, até 64 KiB.") from exc
        gov.validate(manifest)
        return {"manifesto": manifest}
    if op in ("registrar", "revisar", "revogar"):
        gov.check(op != "registrar" or not {"creator", "autor", "iniciador", "createdBy"}.intersection(body),
                  "A autoria é determinada pela sessão e não pode ser alterada.")
        a = SimpleNamespace(action=op, autor=user)
        if op == "registrar":
            a.manifesto, a.documento = tmp / "manifesto", tmp / "roe"
            a.manifesto.write_bytes(unpack(body["manifesto"], 65536))
            a.documento.write_bytes(unpack(body["roe"], 16777216))
        else:
            a.campanha, a.versao = body["id"], int(body["version"])
            a.referencia = body["referencia"]
            if op == "revisar":
                a.hash = gov.digest(unpack(body["roe"], 16777216))
                a.soc = body["soc"]
                a.registro = body.get("registro")
                a.atestado = body.get("atestado")
        gov.require(not db_path.is_symlink(), "base inválida")
        with closing(banco.abrir(db_path, "rw")) as db:
            gov.execute(db, a)
        return {"ok": True}

    groups = group(db_path, compact=op in ("listar", "painel", "origem"))
    latest = {k[0]: k for k in groups}
    # A versão inicial é a fonte de autoria inclusive para campanhas antigas.
    creators = {cid: groups[cid, 1][0][0]["autor"] for cid in latest}
    if op == "origem":
        key = latest.get(body["id"])
        return {"creator": creators.get(body["id"], user), "version": key[1]+1 if key else 1}
    if op == "listar" or (op == "painel" and "snapshot" in body):
        result = []
        for k, records in reversed(list(groups.items())):
            m = records[0][0]["manifesto"]
            result.append(dict(id=k[0], version=k[1], creator=creators[k[0]], company=m["empresa"], owner=m["responsavel"],
                               start=m["inicio"], end=m["fim"], state=status(records) if latest[k[0]] == k else "Superada"))
        info, matches = page(result, body)
        snapshot = gov.digest(json.dumps(matches, sort_keys=True).encode())
        if op == "listar":
            return dict(info, user=user, snapshot=snapshot)
        gov.check(matches and snapshot == body["snapshot"] and "selection" not in body,
                  "O histórico mudou. Atualize os filtros antes de exportar.")
    if op == "painel":
        keys = ([(r["id"], r["version"]) for r in matches]
                if "snapshot" in body else list(latest.values()))
        if "selection" in body:
            keys = [(row["id"], row["version"]) for row in body["selection"]]
            gov.check(keys and len(keys) == len(set(keys)) and all(k in groups for k in keys),
                      "Seleção indisponível. Atualize as campanhas antes de exportar.")
        blocks = [(10, gov.NOTICE), (10, datetime.now(timezone.utc).isoformat()),
                  (12, f"Campanhas   {len({k[0] for k in keys})}   /   Versões   {len(keys)}")]
        for k in keys:
            state = status(groups[k]) if latest[k[0]] == k else "Superada"
            blocks.append((10, f"{k[0]}   v{k[1]}   ·   {state}   ·   {groups[k][0][0]['manifesto']['empresa']}"))
            blocks.append((10, f"Iniciada por {creators[k[0]]} · Versão registrada por {groups[k][0][0]['autor']}"))
        return docs.pdf("Gestão de campanhas", blocks)
    records = groups[body["id"], int(body["version"])]
    if op == "detalhes":
        return {"creator": creators[body["id"]], "history": records, "state": status(records) if latest[body["id"]] == (body["id"], int(body["version"])) else "Superada"}
    if op == "comparar":
        raw = unpack(body["roe"], 16777216)
        original = records[0][0]
        gov.check(gov.digest(raw) == original["roe_sha256"], "Arquivo diferente da ROE registrada.")
        mirror = gov.compare_roe(raw, original["manifesto"])
        previous = groups.get((body["id"], original["versao"] - 1))
        return {"manifesto": original["manifesto"], "roe": mirror, "sha256": original["roe_sha256"],
                "anterior": previous[0][0]["manifesto"] if previous else None}
    if body.get("reports"):
        gov.check(latest[body["id"]] == (body["id"], int(body["version"])) and status(records) == "Conferida",
                  "Anexos exigem versão vigente com conferência humana. Consulte o histórico.")
    paths = []
    for item in body.get("reports", []):
        name = item["name"]
        gov.require(name.endswith(".md") and Path(name).name == name and name.isprintable()
                    and len(paths) < 30, "arquivo inválido")
        path = tmp / name
        with path.open("xb") as f:
            f.write(unpack(item, 4000000))
        paths.append(path)
    findings = []
    rows = docs.evidence(paths, records, findings)
    if op in ("prever-calculadora","calculadora"):
        info = calculadora.preview(records, rows, findings)
        if op == "prever-calculadora":
            return info
        return calculadora.export(info, body["form"])
    if op == "achados":
        return classificacoes.export(findings, body.get("formato"))
    if op == "relatorio":
        return docs.campaign_pdf(records, rows, creators[body["id"]])
    raw = unpack(body["roe"], 16777216)
    event = records[0][0]
    gov.require(gov.digest(raw) == event["roe_sha256"], "ROE divergente")
    if op == "conferir":
        return {"conclusion": docs.conclusion(raw), "evidence": [r[:3] for r in rows]}
    gov.require(op == "pt", "operação inválida")
    return docs.workpaper(records, raw, body["strategy"], rows, body)[0]


class Panel:
    def __init__(self, db, users, host, monitor=None):
        self.monitor = monitor or Monitor()
        self.db, self.users, self.host = db, users, host.removesuffix(":443")
        self.sessions, self.failures = {}, {}
        self.lock = threading.Lock()

    def login(self, user, password, ip):
        now = time.monotonic()
        with self.lock:
            self.failures = {k: v for k, v in self.failures.items() if v[0] > now}
            until, count = self.failures.get(ip, (now+60, 0))
            if count >= 6:
                return None
            self.failures[ip] = until, count+1
            salt, expected = self.users.get(user, (bytes(16), bytes(32)))
            key = hashlib.pbkdf2_hmac("sha256", password.encode(), salt, 600000)
            if not secrets.compare_digest(key, expected) or user not in self.users:
                return None
            del self.failures[ip]
            sid = secrets.token_urlsafe(32)
            self.sessions = {s: v for s, v in self.sessions.items() if v[1] > now}
            self.sessions[sid] = user, now + 1800
            return sid

    def __call__(self, env, start):
        audit_user = None
        started = time.monotonic()
        request_id = secrets.token_hex(8)
        headers = [("X-Request-ID", request_id), ("Cache-Control", "no-store"), ("X-Content-Type-Options", "nosniff"),
                   ("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'"),
                   ("Referrer-Policy", "no-referrer")]

        def send(code, data, mime="application/json"):
            if not isinstance(data, bytes):
                data = json.dumps(data, sort_keys=True).encode()
            duration = round((time.monotonic() - started) * 1000, 1)
            route = path if path in FILES or path in {
                "/auditor", "/auditor-pdf", "/login", "/sair", "/listar", "/origem", "/registrar", "/manifesto",
                "/revisar", "/revogar", "/comparar", "/detalhes", "/pt", "/conferir",
                "/calculadora", "/prever-calculadora", "/painel", "/catalogo", "/achados", "/relatorio"} else "outra"
            print(gov.MARK, json.dumps(dict(request_id=request_id, route=route, status=int(code[:3]), audit_user=audit_user,
                                           duration_ms=duration, response_bytes=len(data))), flush=True)
            headers.append(("Server-Timing", f"app;dur={duration}"))
            start(code, headers + [("Content-Type", mime), ("Content-Length", str(len(data)))])
            return [data]

        path = env["PATH_INFO"]
        if env["wsgi.url_scheme"] != "https" or env.get("HTTP_HOST") != self.host:
            return send("403 Forbidden", {})
        if path in FILES and env["REQUEST_METHOD"] == "GET":
            name, mime = FILES[path]
            return send("200 OK", (STATIC / name).read_bytes(), mime if mime.startswith("image/") else mime+"; charset=utf-8")
        if (env["REQUEST_METHOD"] != "POST" or env.get("HTTP_ORIGIN") != "https://"+self.host
                or env.get("CONTENT_TYPE") != "application/json"):
            return send("403 Forbidden", {})
        op = path.lstrip("/")
        try:
            cookies = SimpleCookie(env.get("HTTP_COOKIE", ""))
            sid = cookies[COOKIE].value if COOKIE in cookies else ""
            with self.lock:
                user, expiry = self.sessions.get(sid, ("", 0))
            if op != "login" and expiry <= time.monotonic():
                return send("401 Unauthorized", {})
            size = int(env.get("CONTENT_LENGTH") or 0)
            if not 0 < size <= (2048 if op == "login" else MAX_BODY):
                return send("413 Content Too Large", {})
            body = json.loads(env["wsgi.input"].read(size), object_pairs_hook=gov.unique)
            if op in ("login", "sair"):
                if op == "login":
                    sid = self.login(body["user"], body["password"], env["REMOTE_ADDR"])
                    if not sid:
                        return send("401 Unauthorized", {})
                else:
                    with self.lock:
                        self.sessions.pop(sid, None)
                    sid = ""
                headers.append(("Set-Cookie", f"{COOKIE}={sid}; Max-Age={1800 if sid else 0}; Secure; HttpOnly; SameSite=Strict; Path=/"))
                return send("200 OK", {})
            if op in ("auditor", "auditor-pdf"):
                audit_user = user
                output = self.monitor.read(body, user, export=op == "auditor-pdf")
            else:
                with tempfile.TemporaryDirectory() as folder:
                    output = action(self.db, user, op, body, Path(folder))
            if isinstance(output, bytes):
                if op == "calculadora":
                    headers.append(("Content-Disposition", 'attachment; filename="hefesto-calculadora.json"'))
                    return send("200 OK", output, "application/json")
                if op == "achados":
                    ext = body["formato"]
                    mime = {"xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
                            "csv": "text/csv; charset=utf-8", "json": "application/json"}[ext]
                    headers.append(("Content-Disposition", f'attachment; filename="hefesto-achados.{ext}"'))
                    return send("200 OK", output, mime)
                ext = "docx" if op == "pt" else "pdf"
                headers.append(("Content-Disposition", f'attachment; filename="hefesto-{op}.{ext}"'))
                return send("200 OK", output, "application/pdf" if ext == "pdf" else
                            "application/vnd.openxmlformats-officedocument.wordprocessingml.document")
            if op == "listar":
                output["remaining"] = max(0, int(expiry - time.monotonic()))
            return send("200 OK", output)
        except gov.ReviewError as exc:
            return send("400 Bad Request", {"message": str(exc)})
        except (ValueError, TypeError, KeyError, FileExistsError) as exc:
            messages = {
                "identificador inválido": "Use identificadores de até 96 caracteres, sem espaços ou segredos.",
                "versão fora de sequência": "Use a próxima versão da campanha. Para uma campanha nova, use 1.",
                "ROE já cadastrada, emitir nova versão": "Este arquivo já foi cadastrado. Anexe a nova ROE.",
                "ROE vencida": "A janela desta ROE terminou. Registre uma nova versão.",
                "ROE divergente": "Use a ROE original desta versão, sem alterações.",
                "hash da ROE divergente": "O arquivo não corresponde à ROE registrada.",
                "arquivo inválido": "Selecione até 30 arquivos Markdown com extensão .md.",
                "endereço duplicado ou conflitante": "Remova endereços repetidos entre as listas de escopo.",
                "janela inválida": "O término UTC deve ser posterior ao início.",
                "escopo vazio": "Informe ao menos um ativo.",
                "campos da campanha": "Confira os campos do manifesto usando o modelo do cadastro.",
                "campos de IA": "Preencha todos os campos do provedor ou desmarque IA.",
                "nome ou IP inválido": "Confira os nomes e IPs. Infraestrutura aceita apenas IPs individuais.",
                "versão inexistente, superada ou revogada": "Versão indisponível. Atualize o histórico.",
            }
            if isinstance(exc, FileExistsError):
                return send("400 Bad Request", {"message": "Selecione arquivos com nomes diferentes."})
            if str(exc) == "cadeia administrativa inválida":
                return send("503 Service Unavailable", {"message": "Falha de integridade. Suspenda o uso e avise a Auditoria."})
            return send("400 Bad Request", {"message": messages.get(str(exc),
                        "Confira o formato dos arquivos e os campos obrigatórios desta etapa.")})
        except Exception as exc:
            incident = request_id
            logging.warning("GASIC|Hefesto incidente %s %s", incident, type(exc).__name__)
            return send("503 Service Unavailable", {"message": f"Serviço indisponível. Informe o código {incident} ao suporte."})


def load_users(lines):
    users = {}
    for line in lines:
        user, salt, key = line.split(":")
        gov.require(user.casefold() not in {u.casefold() for u in users}
                    and len(salt) == 32 and len(key) == 64, "cadastro inválido")
        users[user] = bytes.fromhex(salt), bytes.fromhex(key)
    gov.require(users, "sem usuários")
    return users


def create_app():
    os.umask(0o077)
    users = load_users(Path(os.environ["HEFESTO_PANEL_USERS"]).read_text().splitlines())
    banco.verificar(Path(os.environ["HEFESTO_PANEL_DB"]))
    return Panel(Path(os.environ["HEFESTO_PANEL_DB"]), users, address(),
                 Monitor(os.getenv("HEFESTO_AUDIT_DB"), os.getenv("HEFESTO_AUDIT_CHECKPOINT")))


if __name__ == "__main__":
    make_user(sys.argv[1])
