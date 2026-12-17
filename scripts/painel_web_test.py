"""Teste HTTPS isolado, sem acesso ao banco administrativo real."""
import base64
import hashlib
import http.client
import json
import os
import ssl
import subprocess
import tempfile
import threading
import unittest
from pathlib import Path
from unittest.mock import patch
from wsgiref.simple_server import make_server

import painel_web as web


class WebTest(unittest.TestCase):
    def test_address(self):
        with patch.dict(os.environ, {}, clear=True):
            self.assertEqual(web.address(), "127.0.0.1:8443")
            os.environ.update(HEFESTO_PANEL_IP="192.0.2.20", HEFESTO_PANEL_PORT="9443")
            self.assertEqual(web.address(), "192.0.2.20:9443")
            for ip in ("0.0.0.0", "::", "nome.invalido"):
                os.environ["HEFESTO_PANEL_IP"] = ip
                with self.assertRaises(ValueError):
                    web.address()

    def test_https(self):
        with tempfile.TemporaryDirectory() as folder:
            p = Path(folder)
            subprocess.run(["openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes",
                            "-keyout", "key", "-out", "cert", "-days", "1", "-subj", "/CN=localhost",
                            "-addext", "subjectAltName=IP:127.0.0.1"], cwd=p, check=True,
                           stderr=subprocess.DEVNULL)
            salt = os.urandom(16)
            key = hashlib.pbkdf2_hmac("sha256", b"demo", salt, 600000)
            server = make_server("127.0.0.1", 0, None)
            host = "127.0.0.1:%d" % server.server_port
            web.banco.criar(p/"test.sqlite")
            panel = web.Panel(p/"test.sqlite", {"teste": (salt, key)}, host)
            def wrapper(env, start):
                env["wsgi.url_scheme"] = "https"
                return panel(env, start)
            server.set_app(wrapper)
            tls = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
            tls.load_cert_chain(p/"cert", p/"key")
            server.socket = tls.wrap_socket(server.socket, server_side=True)
            thread = threading.Thread(target=server.serve_forever, daemon=True)
            thread.start()
            try:
                client = http.client.HTTPSConnection(host, context=ssl.create_default_context(cafile=str(p/"cert")), timeout=5)
                headers = {"Origin": "https://"+host, "Content-Type": "application/json"}

                def post(path, payload, code=200):
                    client.request("POST", "/"+path, json.dumps(payload), headers)
                    response = client.getresponse()
                    data = response.read()
                    self.assertEqual(response.status, code, path)
                    if response.getheader("Set-Cookie") and path == "login":
                        cookie = response.getheader("Set-Cookie")
                        self.assertIn("HttpOnly", cookie)
                        headers["Cookie"] = cookie.split(";")[0]
                    return data

                client.request("GET", "/")
                self.assertIn(b"HEFESTO", client.getresponse().read())
                for asset, mime in [("hefesto.gif", "image/gif"), ("hefesto.jpg", "image/jpeg"),
                                    ("favicon.ico", "image/x-icon")]:
                    client.request("GET", "/"+asset)
                    image = client.getresponse()
                    self.assertEqual(image.getheader("Content-Type"), mime)
                    self.assertEqual(image.read(), (web.STATIC / asset).read_bytes())
                post("listar", {}, 401)
                post("login", dict(user="teste", password="demo"))
                with patch.dict(headers, Origin="https://example.invalid"):
                    post("listar", {}, 403)
                def encode(raw):
                    return {"data": base64.b64encode(raw).decode()}
                demo = web.docs.DOCS/"templates"/"campanha.exemplo.json"
                roe = encode(("Manifesto Hefesto — " + json.dumps(json.loads(demo.read_bytes()))).encode())
                manifest = encode(demo.read_bytes())
                self.assertEqual(json.loads(post("manifesto", dict(manifesto=manifest)))["manifesto"]["campanha"], "DEMO-001")
                post("manifesto", dict(manifesto=encode(b"{")), 400)
                self.assertFalse(json.loads(post("listar", {}))["rows"])
                post("registrar", dict(manifesto=manifest, roe=roe))
                row = json.loads(post("listar", {}))["rows"][0]
                self.assertEqual(row["id"], "DEMO-001")
                self.assertTrue(post("painel", {}).startswith(b"%PDF"))
                self.assertTrue(post("painel", dict(selection=[row])).startswith(b"%PDF"))
                post("painel", dict(selection=[]), 400)
                post("painel", dict(selection=[row, row]), 400)
                post("painel", dict(selection=[dict(row, version=9)]), 400)
                self.assertTrue(post("relatorio", row).startswith(b"%PDF"))
                self.assertTrue(post("pt", dict(row, roe=roe, strategy="Conferência")).startswith(b"PK"))
                post("revogar", dict(row, referencia="REF-1"))
                self.assertEqual(json.loads(post("listar", {}))["rows"][0]["state"], "Revogada")
                post("sair", {})
                post("listar", {}, 401)
                client.close()
            finally:
                server.shutdown()
                server.server_close()
                thread.join()


if __name__ == "__main__":
    unittest.main()
