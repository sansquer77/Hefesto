"""Validação local do pacote isolado de homologação."""
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

class Lab(unittest.TestCase):
    def test_bundle(self):
        with tempfile.TemporaryDirectory() as root:
            out = Path(root) / "bundle"
            package = Path(__file__).resolve().parents[1] / "deploy/lab/package.py"
            subprocess.run([sys.executable, "-B", str(package), str(out)], check=True)
            self.assertFalse(list(out.rglob("*.docx")))
            subprocess.run([sys.executable, "-B", "-c", """
import lab
import os
from pathlib import Path
app = lab.create_app('..')
def get(path, expected, **params):
    env = dict(PATH_INFO=path, REQUEST_METHOD='GET', HTTP_HOST=os.environ['LAB_DOMAIN'])
    status = []
    result = app(dict(env, **params), lambda code, headers: status.append(code))
    assert int(status[0][:3]) == expected, status
    return b''.join(result)
get('/healthz',200)
get('/',403)
headers = dict(HTTP_DO_CONNECTING_IP='192.0.2.1', HTTP_X_FORWARDED_PROTO='https')
assert b'data-lab' in get('/',200,**headers)
get('/',403,**dict(headers, HTTP_HOST='outro.invalid'))
get('/',403,**dict(headers, HTTP_DO_CONNECTING_IP='192.0.2.2'))
get('/',403,**dict(headers, HTTP_X_FORWARDED_PROTO='http'))
get('/pt',403,**headers)
Path('../hefesto-lab.sqlite').rename('../indisponivel')
get('/healthz',503)
"""], cwd=out/"scripts", env=dict(os.environ, PYTHONPATH="",
                  LAB_DOMAIN="teste.ondigitalocean.app", LAB_IPS="192.0.2.1",
                  LAB_USERS="teste:"+"a"*32+":"+"b"*64), check=True)
