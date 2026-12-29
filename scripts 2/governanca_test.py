"""Testes offline com diretório temporário e manifesto fictício."""
import json
import sqlite3
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

HERE = Path(__file__).resolve().parent


class TestRegistro(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.base = Path(tmp.name)
        self.db = self.base / "teste.sqlite"
        self.roe = self.base / "demo.md"
        self.roe.write_text("documento fictício")
        self.file = self.base / "demo.json"
        self.m = json.loads((HERE.parent / "docs/templates/campanha.exemplo.json").read_text())
        self.m["fim"] = "2099-12-31T00:00:00Z"

    def cli(self, *args, ok=True):
        r = subprocess.run([sys.executable, "-I", str(HERE / "governanca.py"), self.db, *args],
                           cwd=self.base, capture_output=True, text=True)
        self.assertEqual(r.returncode, 0 if ok else 1, r.stderr)
        return r.stdout

    def register(self, ok=True):
        self.file.write_text(json.dumps(self.m))
        self.roe.write_text("Manifesto Hefesto — " + json.dumps(self.m))
        return self.cli("registrar", self.file, self.roe, "--autor", "autor", ok=ok)

    def test_cycle(self):
        result = self.register()
        checkpoint = result.split()[-1]
        sha = result.split("ROE ")[1].split()[0]
        self.register(False)
        review = ["revisar", "DEMO-001", "1", "--referencia", "ref", "--soc", "soc", "--hash", sha, "--registro", "EXT-1", "--atestado"]
        self.cli(*review, "--autor", "AUTOR", ok=False)
        self.cli(*review, "--autor", "revisor")
        self.cli("revogar", "DEMO-001", "1", "--autor", "autor", "--referencia", "decisao")
        self.cli(*review, "--autor", "revisor", ok=False)
        self.m["versao"] = 2
        self.file.write_text(json.dumps(self.m))
        self.cli("registrar", self.file, self.roe, "--autor", "autor", ok=False)
        self.register()
        out = self.cli("relatorio", "--checkpoint", checkpoint)
        self.assertIn("Eventos 4", out)
        self.assertNotIn("192.0.2.10", out)
        self.cli("relatorio", "--checkpoint", "0"*64, ok=False)

    def test_invalid(self):
        self.m["ia"]["api_key"] = "simulado"
        self.register(False)
        self.m["ia"] = None
        self.m["exclusoes"] = ["SISTEMA.EXAMPLE."]
        self.register(False)
        self.m["exclusoes"] = []
        self.m["fim"] = self.m["inicio"]
        self.register(False)

    def test_integrity(self):
        self.register()
        db = sqlite3.connect(self.db)
        self.addCleanup(db.close)
        with self.assertRaises(sqlite3.IntegrityError):
            db.execute("DELETE FROM journal")
        db.execute("DROP TRIGGER block_UPDATE")
        db.execute("UPDATE journal SET payload='{}'")
        db.commit()
        self.cli("relatorio", ok=False)


if __name__ == "__main__":
    unittest.main()

