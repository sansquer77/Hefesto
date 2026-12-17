"""Gerar uma vez por release e plataforma, somente com wheels aprovadas."""
import hashlib
import json
from pathlib import Path
import subprocess
import sys
import tempfile
from urllib.parse import urlsplit
from urllib.request import url2pathname

wheels = Path(sys.argv[1]).resolve(strict=True)
requirements = Path(__file__).with_name("painel-requirements.txt")
with tempfile.TemporaryDirectory() as tmp:
    report = Path(tmp) / "report.json"
    subprocess.run([sys.executable, "-m", "pip", "--isolated", "install", "-q",
                    "--dry-run", "--ignore-installed", "--report", str(report),
                    "--no-index", "--only-binary=:all:", "--find-links", str(wheels),
                    "-r", str(requirements)], check=True)
    lines = []
    for entry in json.loads(report.read_text())["install"]:
        url = urlsplit(entry["download_info"]["url"])
        path = Path(url2pathname(url.path)).resolve()
        if url.scheme != "file" or path.parent != wheels or path.suffix != ".whl":
            raise ValueError("artefato fora do conjunto aprovado")
        with path.open("rb") as f:
            digest = hashlib.file_digest(f, "sha256").hexdigest()
        meta = entry["metadata"]
        lines.append(f'{meta["name"]}=={meta["version"]} --hash=sha256:{digest}')
    if not lines:
        raise ValueError("resolução vazia")
    print(*sorted(lines), sep="\n")
