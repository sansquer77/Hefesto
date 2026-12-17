import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch
from zipfile import ZipFile

import catalogo
import classificacoes
from governanca import ReviewError


def fixture(folder):
    cve, cwe, db = [folder / name for name in ("v5.zip", "cwe.zip", "refs.sqlite")]
    with ZipFile(cve, "w") as archive:
        for i in range(21):
            code = f"CVE-2099-{1000+i}"
            state = "REJECTED" if i==1 else "PUBLISHED"
            field = "rejectedReasons" if i==1 else "descriptions"
            record = dict(dataVersion="5.1", dataType="CVE_RECORD",
                          cveMetadata=dict(cveId=code, state=state),
                          containers=dict(cna={field:[dict(lang="en",value="Simulação local "+str(i))]}))
            archive.writestr("cves/2099/1xxx/"+code+".json", json.dumps(record))
    with ZipFile(cwe, "w") as archive:
        archive.writestr("sample.xml", """<Weakness_Catalog xmlns="urn:test" Version="TESTE">
        <Weaknesses><Weakness ID="20" Name="Exemplo fictício" Status="Stable">
        <Description>Descrição sintética</Description></Weakness>
        <Weakness ID="999999" Name="Antigo" Status="Deprecated"/></Weaknesses></Weakness_Catalog>""")
    sha = catalogo.build(cve,cwe,"a"*40,db,catalogo.sha(cve),catalogo.sha(cwe))
    return dict(HEFESTO_CATALOGO=str(db), HEFESTO_CATALOGO_SHA256=sha)


class Catalog(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.folder = Path(temp.name)
        self.env = fixture(self.folder)
        env = patch.dict(os.environ, self.env)
        env.start()
        self.addCleanup(env.stop)

    def test_tabs(self):
        self.assertTrue(catalogo.search(dict(kind="CVE"))["more"])
        self.assertEqual(len(catalogo.search(dict(kind="CVE",page=2))["rows"]),1)
        self.assertIn("Simulação",catalogo.search(dict(kind="CVE",detail="CVE-2099-1000"))["original"])
        self.assertEqual(catalogo.search(dict(kind="CWE",query="sintética"))["rows"][0][0],"CWE-20")
        self.assertFalse(catalogo.search(dict(kind="CWE",query="CVE-2099-1000"))["rows"])
        with self.assertRaises(ReviewError):
            catalogo.search(dict(kind="CWE",detail="CVE-2099-1000"))

    def test_no_automatic_approval(self):
        event = dict(manifesto=dict(campanha="X",versao=1))
        with catalogo.opened() as src:
            for code, status in (("CVE-2099-1000","Localizado"),("CVE-2099-1001","Rejeitado"),
                                 ("CWE-999999","Descontinuado"),("CWE-100","Não localizado")):
                row, text = classificacoes.classify({},event,"hash",1,code,"T",src)
                self.assertIn(status,text)
                self.assertIn(classificacoes.PENDING,row["situacao"])
                self.assertFalse(row["cve"] or row["cwe"])

    def test_bad_hash(self):
        with patch.dict(os.environ,HEFESTO_CATALOGO_SHA256="a"*64), self.assertRaises(ReviewError):
            catalogo.search(dict(kind="CVE"))
        with self.assertRaises(ReviewError):
            catalogo.build(self.folder/"v5.zip",self.folder/"cwe.zip","a"*40,
                           self.folder/"other","invalid","invalid")
        self.assertFalse((self.folder/"other").exists())

