import hashlib
import json
from pathlib import Path
import sqlite3
import tempfile
import unittest
from unittest.mock import patch

from monitor import Monitor, ReviewError


class MonitorTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.path = Path(tmp.name) / "actions.sqlite"
        self.writer = sqlite3.connect(self.path)
        self.addCleanup(self.writer.close)
        self.writer.execute("CREATE TABLE audit_events(id INTEGER PRIMARY KEY, event_json TEXT, previous_hash TEXT, event_hash TEXT)")
        self.head = "0"*64
        self.monitor = Monitor(self.path)

    def append(self, agent):
        raw = json.dumps(dict(agent_key=agent, phase="result", tool_use_id="abc",
                              is_error=True, input="SECRET", output="SECRET"))
        digest = hashlib.sha256((self.head+"\n"+raw).encode()).hexdigest()
        self.writer.execute("INSERT INTO audit_events VALUES(NULL,?,?,?)", (raw,self.head,digest))
        self.writer.commit()
        self.head = digest

    def test_missing_or_writable(self):
        for monitor in (self.monitor, Monitor()):
            with self.assertRaises(ReviewError):
                monitor.read({}, "user")

    @patch("monitor.os.access", return_value=False)
    def test_snapshot(self, access):
        for i in range(51):
            self.append("agent")
        data = self.monitor.read({}, "user")
        self.assertEqual((data["total"], len(data["rows"]), data["counts"]["errors"]), (51,50,51))
        self.assertNotIn("SECRET", json.dumps(data))
        self.assertTrue(self.monitor.read(data,"user",True).startswith(b"%PDF"))
        self.append("outro")
        self.assertEqual(self.monitor.read({"query":"OUTRO"},"user")["matched"], 1)
        with self.assertRaises(ReviewError):
            self.monitor.read(data,"user",True)
        self.writer.execute("DELETE FROM audit_events WHERE id=52")
        self.writer.commit()
        with self.assertRaises(ReviewError):
            self.monitor.read({}, "user")

    @patch("monitor.os.access", return_value=False)
    def test_integrity(self, access):
        self.append("agent")
        with self.assertRaises(ReviewError):
            Monitor(self.path,"f"*64).read({},"user")
        self.assertTrue(Monitor(self.path,self.head).read({},"user")["anchored"])
        self.writer.execute("UPDATE audit_events SET event_json='{}'")
        self.writer.commit()
        with self.assertRaises(ReviewError):
            self.monitor.read({}, "user")
