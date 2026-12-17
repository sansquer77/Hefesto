"""Executar com WorkingDirectory apontando para scripts/."""
import os
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))
from painel_web import address

bind = address()
workers = 1  # sessões e limitação de tentativas locais ao processo
threads = 4
timeout = 60
certfile = os.environ["HEFESTO_PANEL_CERT"]
keyfile = os.environ["HEFESTO_PANEL_KEY"]
if not all(Path(p).is_file() for p in (certfile, keyfile)):
    raise RuntimeError("Certificado e chave TLS obrigatórios")
forwarded_allow_ips = ""
secure_scheme_headers = {}
