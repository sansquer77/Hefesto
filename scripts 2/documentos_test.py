import tempfile
import unittest
from pathlib import Path
from io import BytesIO
from docx import Document
import documentos as d


class Reports(unittest.TestCase):
    def setUp(self):
        self.raw = "Conclusão do teste — Conclusão fictícia".encode()
        self.m = dict(campanha="DEM", versao=1, roe="REF")
        self.e = [(dict(roe_sha256=d.digest(self.raw), manifesto=self.m), "")]
        self.strategy = "1. Verificação\n2. Conferência"

    def test_strategy(self):
        with tempfile.TemporaryDirectory() as tmp:
            file = Path(tmp)/"demo.md"
            file.write_text("# Relatório\n### 1. [LOW] Teste\nResumo local\n**PoC / Evidence:**\nSEGREDO\nGASIC|Hefesto\n")
            self.m["evidencias"] = [dict(tarefa="T-01", sha256=d.digest(file.read_bytes()), conciliacao="C-01")]
            self.e.append((dict(atestado=True, autor="revisor", registro="EXT",
                                manifesto_sha256=d.canonical_hash(self.m), roe_sha256=d.digest(self.raw)), ""))
            rows = d.evidence([file], self.e)
        self.assertIn("Resumo local", rows[0][2])
        self.assertNotIn("SEGREDO", rows[0][2])
        data, pending = d.workpaper(self.e, self.raw, self.strategy, rows, {})
        t = Document(BytesIO(data)).tables
        self.assertEqual(t[1].cell(1, 0).text, self.strategy)
        self.assertIn("E01 · L2", t[3].cell(2, 2).text)
        self.assertEqual(t[5].cell(1, 0).text, "Conclusão fictícia")
        self.assertIn("Universo", pending)

    def test_limits(self):
        for raw, strategy in [(self.raw, ""), (b"wrong", self.strategy)]:
            with self.assertRaises(ValueError):
                d.workpaper(self.e, raw, strategy, [], {})
        with self.assertRaises(ValueError):
            d.conclusion(self.raw+b"\n"+self.raw)
        data, _ = d.workpaper(self.e, self.raw, self.strategy, [], {})
        self.assertIn("LIMITAÇÃO", Document(BytesIO(data)).tables[5].cell(1, 0).text)

    def test_pdf(self):
        self.assertTrue(d.pdf("Painel", [(10, "<teste> & ç")]).startswith(b"%PDF"))


if __name__ == "__main__":
    unittest.main()
