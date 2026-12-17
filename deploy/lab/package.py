"""Gerar somente o contexto administrativo, sem dados ou documentos internos."""
from pathlib import Path
from shutil import copyfile
import sys

lab = Path(__file__).resolve().parent
scripts = lab.parents[1] / "scripts"
out = Path(sys.argv[1])
out.mkdir(mode=0o700)
ui = out / "scripts/painel_web"
ui.mkdir(parents=True)
for name in ("painel_web", "campanhas", "governanca", "banco_painel", "documentos"):
    copyfile(scripts / f"{name}.py", out / "scripts" / f"{name}.py")
copyfile(lab / "lab.py", out / "scripts/lab.py")
copyfile(lab / "Dockerfile", out / "Dockerfile")
copyfile(lab.parent / "painel-requirements.txt", out / "painel-requirements.txt")
for name in ("index.html", "painel.js", "painel.css"):
    text = (scripts / "painel_web" / name).read_text()
    if name == "index.html":
        text = text.replace("<main>", '<main data-lab="true"><p role="status">HOMOLOGAÇÃO · Dados descartáveis · Use somente exemplos fictícios · Word indisponível</p>')
    (ui / name).write_text(text)
