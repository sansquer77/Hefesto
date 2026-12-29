import hashlib
import io
import sqlite3
import tempfile
import unittest
from contextlib import redirect_stdout
from pathlib import Path

import auditor


class AuditorTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        path = Path(tmp.name) / "actions.sqlite"
        self.writer = sqlite3.connect(path)
        self.addCleanup(self.writer.close)
        self.writer.execute("CREATE TABLE audit_events(id INTEGER PRIMARY KEY, "
                            "event_json TEXT, previous_hash TEXT, event_hash TEXT)")
        self.append(auditor.GENESIS)
        self.db = auditor.reader(path)
        self.addCleanup(self.db.close)

    def append(self, head):
        raw = r'{"tool":"test\n<script>","output":"SECRET","agent_key":"worker"}'
        digest = hashlib.sha256((head + "\n" + raw).encode()).hexdigest()
        self.writer.execute("INSERT INTO audit_events VALUES(NULL,?,?,?)", (raw, head, digest))
        self.writer.commit()

    def test_readonly_report(self):
        with self.assertRaises(sqlite3.OperationalError):
            self.db.execute("DELETE FROM audit_events")
        output = io.StringIO()
        with redirect_stdout(output):
            auditor.run(self.db, False)
        self.assertNotIn("SECRET", output.getvalue())
        self.assertNotIn("\n<script>", output.getvalue())
        self.assertIn("worker", output.getvalue())

    def test_checkpoint_detects_removed_suffix(self):
        _, first, _ = next(auditor.events(self.db))
        self.append(first)
        second = list(auditor.events(self.db))[-1][1]
        with redirect_stdout(io.StringIO()):
            auditor.run(self.db, False, first)
            self.writer.execute("DELETE FROM audit_events WHERE id=2")
            self.writer.commit()
            with self.assertRaises(ValueError):
                auditor.run(self.db, False, second)

    def test_follow_and_tampering(self):
        index, head, _ = next(auditor.events(self.db))
        self.append(head)
        self.assertEqual(next(auditor.events(self.db, index, head))[0], 2)
        self.writer.execute("UPDATE audit_events SET event_json='{}'")
        self.writer.commit()
        for checkpoint in [(), (index, head)]:
            with self.assertRaises(ValueError):
                list(auditor.events(self.db, *checkpoint))


if __name__ == "__main__":
    unittest.main()
