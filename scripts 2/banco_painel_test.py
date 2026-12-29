import sqlite3
import tempfile
import unittest
from contextlib import closing
from pathlib import Path

import banco_painel as banco
import campanhas


class Recuperacao(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.base = Path(tmp.name) / "base"
        self.copy = self.base.with_name("backup")
        self.new = self.base.with_name("nova")
        banco.criar(self.base)

    def test_online_wal(self):
        with closing(banco.abrir(self.base, "rw")) as db:
            db.execute("PRAGMA journal_mode=WAL")
            payload = '{"campanha":"TESTE","versao":1}'
            head = banco.gov.digest((banco.gov.ROOT + "\n" + payload).encode())
            db.execute("INSERT INTO journal VALUES(1,?,?)", (payload, head))
            db.commit()
            db.execute("INSERT INTO journal VALUES(2,'{}','pendente')")
            self.assertEqual(banco.criar(self.copy, self.base), (1, head))
        self.assertEqual(banco.criar(self.new, self.copy, banco.sha(self.copy)), (1, head))
        self.assertEqual(campanhas.group(self.new), campanhas.group(self.base))
        self.assertEqual(self.new.stat().st_mode & 0o777, 0o600)

    def test_sem_sobrescrita(self):
        with self.assertRaises(FileExistsError):
            banco.criar(self.base)
        self.new.with_name("nova-wal").touch()
        with self.assertRaises(FileExistsError):
            banco.criar(self.new, self.base)

    def test_hash_incorreto(self):
        with self.assertRaises(ValueError):
            banco.criar(self.new, self.base, "0"*64)
        self.assertFalse(self.new.exists())

    def test_base_ausente(self):
        with self.assertRaises(ValueError):
            campanhas.group(self.new)
        with self.assertRaises(ValueError):
            banco.abrir(self.new, "rw")
        self.assertFalse(self.new.exists())

    def test_cadeia_invalida(self):
        with closing(sqlite3.connect(self.base)) as db:
            db.execute("INSERT INTO journal VALUES(1,'{}','erro')")
            db.commit()
        with self.assertRaises(ValueError):
            banco.criar(self.copy, self.base)
        self.assertFalse(self.copy.exists())

    def test_estrutura_invalida(self):
        with closing(sqlite3.connect(self.base)) as db:
            db.execute("DROP TRIGGER block_DELETE")
        with self.assertRaises(ValueError):
            banco.verificar(self.base)
