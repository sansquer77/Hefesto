"""Controles P0 em base descartável, sem serviços externos."""
import base64
from contextlib import redirect_stdout
import copy
import io
import json
from pathlib import Path
import tempfile
import unittest

from docx import Document
from unittest.mock import patch
from openpyxl import load_workbook

import campanhas
import governanca as g
import painel_web as web


def upload(raw, name="relatorio.md"):
    return dict(data=base64.b64encode(raw).decode(), name=name)


class Links(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        web.banco.criar(Path(tmp.name) / "base")
        self.db = Path(tmp.name) / "base"
        base = web.docs.DOCS / "exemplo-manual"
        self.m = json.loads((base / "manifesto.json").read_bytes())
        self.m["fim"] = "2099-12-31T00:00:00Z"
        self.raw = (base / "relatorio.md").read_bytes()
        self.body = dict(id=self.m["campanha"], version=1, registro="EXT-1",
                         soc="SOC-1", referencia="REV-1", atestado=True, strategy="Teste",
                         reports=[upload(self.raw)])

    def call(self, op, data=None, user="revisor"):
        with tempfile.TemporaryDirectory() as tmp, redirect_stdout(io.StringIO()):
            return web.action(self.db, user, op, self.body if data is None else data, Path(tmp))

    def register(self, m=None, roe=None):
        m = m or self.m
        self.body["roe"] = upload(roe or ("Manifesto Hefesto — " + json.dumps(m)).encode())
        self.call("registrar", dict(manifesto=upload(json.dumps(m).encode()), roe=self.body["roe"]), "autor")

    def test_calculadora_mista(self):
        empty = (b"# Teste sem achados\nCampanha: TREINO-001\n" +
                 "Versão: 1\nTarefa: T-002\n- Confirmed findings: **0**\nGASIC|Hefesto\n".encode())
        self.m["evidencias"].append(dict(tarefa="T-002",sha256=g.digest(empty)))
        self.register()
        self.body["reports"].append(upload(empty,"zero.md"))
        with self.assertRaises(g.ReviewError):
            self.call("prever-calculadora")
        self.call("revisar")
        info = self.call("prever-calculadora")
        self.assertEqual([x["task"] for x in info["tests"]],["T-001","T-002"])
        entries = []
        for i, test in enumerate(info["tests"],1):
            fields = {k: "" if "" in vals else "Não" for k,vals in info["options"].items()}
            fields.update({k:dict.fromkeys(flags,"Não") for k,flags in info["flags"].items()})
            entries.append(dict(fields,item=f"C01-0{i}",desc=test["desc"],sigla="AAA",
                                origin=test["origin"],efetivo="Sim" if i==2 else "Não"))
        form = dict(info["meta"],os="OS-1",obj="Objetivo",confirmed=True,entries=entries,
                    apps=[dict(sigla="AAA",nome="Aplicação",tier="Tier 1",bia="Sim")])
        def download(**changes):
            return json.loads(self.call("calculadora",dict(self.body,form=dict(form,**changes))))
        result = download()
        self.assertEqual(set(result),{"schemaVersion","regua","meta","vulns","mit"})
        self.assertEqual([r["efetivo"] for r in result["vulns"]],["Não","Sim"])
        self.assertEqual(result["vulns"][1]["cwe"],"")
        extra = dict(entries[1],item="C01-03",origin="manual",efetivo="Oportunidade de Melhoria")
        self.assertEqual(len(download(entries=entries+[extra])["vulns"]),3)
        for invalid in [entries[:1],entries+[extra,extra],[dict(entries[0],cwe="CWE-20"),entries[1]]]:
            with self.assertRaises(g.ReviewError):
                download(entries=invalid)
        with self.assertRaises(g.ReviewError):
            download(confirmed=False)
        with self.assertRaises(g.ReviewError):
            self.call("prever-calculadora",dict(self.body,reports=self.body["reports"][:1]))

    def test_calculadora_zero(self):
        self.raw = self.raw.split(b"## Summary")[0]+b"- **Total findings**: 0\nGASIC|Hefesto\n"
        self.m["evidencias"][0]["sha256"] = g.digest(self.raw)
        self.body["reports"] = [upload(self.raw)]
        self.register()
        self.call("revisar")
        item, = self.call("prever-calculadora")["tests"]
        self.assertEqual(item["status"],"Zero achados declarados")
        self.assertNotIn("efetivo",item)

    def test_paginas_filtros_e_exportacao(self):
        for i in range(12):
            m = dict(self.m, campanha=f"TESTE-{i}", empresa="São Paulo", evidencias=[])
            self.register(m)
        options = dict(page=2, size=10, query="sao paulo")
        data = self.call("listar", options)
        self.assertEqual((data["matched"], data["pages"], len(data["rows"])), (12, 2, 2))
        self.assertEqual(sum(data["counts"].values()), 12)
        self.assertEqual(self.call("origem", {"id":"TESTE-11"})["creator"], "autor")
        report = dict(options, snapshot=data["snapshot"])
        self.assertTrue(self.call("painel", report).startswith(b"%PDF"))
        self.call("revogar", dict(id="TESTE-0", version=1, referencia="REV"))
        with self.assertRaises(g.ReviewError):
            self.call("painel", report)
        data = self.call("listar", dict(options, state="Revogada"))
        self.assertEqual((data["page"], data["matched"]), (1, 1))
        for invalid in [dict(page=0), dict(size=10000), dict(query=[])]:
            with self.assertRaises(g.ReviewError):
                self.call("listar", invalid)

    def test_classificacoes(self):
        self.register()
        self.call("revisar")
        body = dict(self.body, formato="json", conferido=True, cwe="CWE-9999999")
        row, = json.loads(self.call("achados", body))
        self.assertEqual(row["situacao"], "Pendente de conferência")
        self.assertFalse(row["cwe"])
        self.assertIn("Pendente de conferência", self.call("achados",dict(body,formato="csv")).decode())
        doc = Document(io.BytesIO(self.call("pt")))
        self.assertIn("Pendente de conferência", doc.tables[3].cell(3,1).text)
        from catalogo_test import fixture
        env = fixture(self.db.parent)
        entry = dict(row, catalogo_sha256=env["HEFESTO_CATALOGO_SHA256"],
                     fundamento="Conferência independente", aplicabilidade_conferida=True, conferido=True, revisor="revisor", protocolo="REV-01",
                     cwe="CWE-20", justificativa_cve="Exemplo local", ativo="teste",
                     recomendacao="=1+1", referencias="https://cwe.mitre.org/data/definitions/20.html",
                     cvss="0.0", vetor="CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:N/I:N/A:N")
        path = self.db.parent / "catalog.json"
        def apply(**changes):
            raw = json.dumps([dict(entry, **changes)]).encode()
            path.write_bytes(raw)
            return patch.dict("os.environ", HEFESTO_CLASSIFICACOES=str(path),
                              HEFESTO_CLASSIFICACOES_SHA256=g.digest(raw))
        with apply():
            self.assertFalse(json.loads(self.call("achados",body))[0]["cwe"])
        settings = patch.dict("os.environ",env)
        settings.start()
        self.addCleanup(settings.stop)
        for change in [dict(aplicabilidade_conferida=False),dict(catalogo_sha256="antigo"),
                       dict(fundamento=""),dict(revisor="AUTOR"),dict(linha=99),dict(cwe="CWE-99"),
                       dict(versao=2),dict(conferido=False),dict(cwe="")]:
            with apply(**change):
                self.assertFalse(json.loads(self.call("achados",body))[0]["cwe"])
        with apply():
            self.assertEqual(json.loads(self.call("achados",body))[0]["cwe"], "CWE-20")
            sheet = load_workbook(io.BytesIO(self.call("achados",dict(body,formato="xlsx")))).active
            cell = next(c for c in sheet[2] if c.value=="=1+1")
            self.assertEqual(cell.data_type, "s")
            path.write_text("[]")
            with self.assertRaises(g.ReviewError):
                self.call("relatorio")

    def test_autoria_permanente(self):
        self.register()
        second = dict(self.m, versao=2, responsavel="outra")
        raw = json.dumps(second).encode()
        body = dict(manifesto=upload(raw), roe=upload("Manifesto Hefesto — ".encode()+raw))
        for key in ("creator", "autor"):
            with self.assertRaises(g.ReviewError):
                self.call("registrar", {**body, key: "terceiro"}, "outra")
        self.call("registrar", body, "outra")
        for user in ("autor", "outra", "terceiro"):
            rows = self.call("listar", {}, user)["rows"]
            self.assertEqual([r["creator"] for r in rows], ["autor", "autor"])
            self.assertEqual(rows[0]["owner"], "outra")
            detail = self.call("detalhes", rows[0], user)
            self.assertEqual(detail["creator"], "autor")
            self.assertEqual(detail["history"][0][0]["autor"], "outra")

    def test_unrelated_and_conflicting(self):
        for raw in (b"sem correspondencia", ("Manifesto Hefesto — " + json.dumps(dict(self.m, versao=2))).encode(),
                    ("Manifesto Hefesto — " + json.dumps(self.m) + "\n").encode()*2):
            with self.assertRaises(g.ReviewError):
                self.register(roe=raw)
            self.assertEqual(self.call("listar")["rows"], [])

    def test_review(self):
        self.register()
        self.assertEqual(self.call("comparar")["roe"], self.m)
        for changes in (dict(atestado=False), dict(atestado="true"), dict(registro=""),
                        dict(registro="SOC-1"), dict(roe=upload(b"diferente"))):
            with self.assertRaises(ValueError):
                self.call("revisar", dict(self.body, **changes))
        with self.assertRaises(ValueError):
            self.call("revisar", user="autor")
        self.call("revisar")
        review = self.call("detalhes")["history"][-1][0]
        self.assertFalse(review["verificacao_externa"])
        self.assertEqual(review["manifesto_sha256"], g.canonical_hash(self.m))
        self.assertEqual(self.call("listar")["rows"][0]["state"], "Conferida")
        self.assertEqual(campanhas.status([({"manifesto": self.m}, ""), ({"acao": "revisar"}, "")]), "Legada")

    def test_same_name_and_altered_content(self):
        self.register()
        with self.assertRaises(g.ReviewError):
            self.call("pt")
        self.call("revisar")
        for op in ("pt", "relatorio", "conferir"):
            for raw in (self.raw+b"\n", self.raw.replace(b"TREINO-001", b"TREINO-002")):
                with self.assertRaises(g.ReviewError):
                    self.call(op, dict(self.body, reports=[upload(raw)]))
        self.assertTrue(self.call("relatorio").startswith(b"%PDF"))
        doc = Document(io.BytesIO(self.call("pt")))
        self.assertIn(g.NOTICE, " ".join(c.text for r in doc.tables[7].rows for c in r.cells))
        self.call("revogar")
        with self.assertRaises(g.ReviewError):
            self.call("relatorio")

    def test_conflicting_task_even_with_registered_hash(self):
        self.m["evidencias"][0]["tarefa"] = "T-2"
        self.register()
        self.call("revisar")
        for op in ("pt", "relatorio"):
            with self.assertRaises(g.ReviewError):
                self.call(op)

    def test_other_campaign_and_version(self):
        self.register()
        self.call("revisar")
        with self.assertRaises(g.ReviewError):
            self.register(dict(self.m, campanha="TREINO-002"))
        self.register(dict(self.m, versao=2))
        with self.assertRaises(g.ReviewError):
            self.call("relatorio")
        self.body["version"] = 2
        self.call("revisar")
        with self.assertRaises(g.ReviewError):
            self.call("relatorio")

    def test_legacy_requires_reference(self):
        raw = b"# Documento\n- Confirmed findings: **0**\nGASIC|Hefesto\n"
        self.body.update(reports=[upload(raw)])
        self.m["evidencias"][0]["sha256"] = g.digest(raw)
        self.register()
        self.call("revisar")
        with self.assertRaises(g.ReviewError):
            self.call("pt")
        new = copy.deepcopy(self.m)
        new["versao"] = 2
        new["evidencias"][0]["conciliacao"] = "CONC-7"
        self.register(new)
        self.body["version"] = 2
        self.call("revisar")
        doc = Document(io.BytesIO(self.call("pt")))
        self.assertIn("CONC-7", " ".join(c.text for r in doc.tables[7].rows for c in r.cells))


if __name__ == "__main__":
    unittest.main()
