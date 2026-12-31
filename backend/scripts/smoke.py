"""Build and smoke-test a real API process using disposable local SQLite data."""
import argparse
import io
import json
import os
from pathlib import Path
import secrets
import socket
import subprocess
import tempfile
import time
import urllib.error
import urllib.request
import zipfile

parser = argparse.ArgumentParser()
parser.add_argument('--go', default='go')
args = parser.parse_args()
root = Path(__file__).resolve().parents[1]
flags = subprocess.CREATE_NO_WINDOW if os.name == 'nt' else 0
with tempfile.TemporaryDirectory(prefix='ozon-smoke-') as directory:
    temp = Path(directory)
    suffix = '.exe' if os.name == 'nt' else ''
    binaries = {}
    for command in ['api', 'bootstrap']:
        target = temp / (command + suffix)
        subprocess.run([args.go, 'build', '-o', str(target), './cmd/' + command], cwd=root, check=True)
        binaries[command] = target
    with socket.socket() as probe:
        probe.bind(('127.0.0.1', 0))
        port = probe.getsockname()[1]
    environment = os.environ.copy()
    environment.update(APP_ENV='local', DB_DRIVER='sqlite', DB_DSN=str(temp / 'test.db'),
                       DATA_DIR=str(temp / 'data'), HTTP_ADDR=f'127.0.0.1:{port}',
                       PUBLIC_URL=f'http://127.0.0.1:{port}', RUN_WORKER='false',
                       REDIS_URL='', RABBITMQ_URL='', SMS_GATEWAY_URL='',
                       BOOTSTRAP_PASSWORD=secrets.token_urlsafe(20))
    for key in ['JWT_SECRET', 'ENCRYPTION_KEY', 'STITCH_API_KEY']:
        environment.pop(key, None)
    subprocess.run([str(binaries['bootstrap']), '-mobile', '13800000001', '-nickname', 'smoke'],
                   cwd=root, env=environment, check=True, capture_output=True, creationflags=flags)
    with (temp / 'api.log').open('wb') as log:
        process = subprocess.Popen([str(binaries['api'])], cwd=root, env=environment,
                                   stdout=log, stderr=log, creationflags=flags)
        try:
            base = f'http://127.0.0.1:{port}'
            token = ''
            def request(path, data=None, expected=200):
                headers = {'Client': 'pc', 'X-Device-Id': 'smoke-device', 'Content-Type': 'application/json'}
                if token:
                    headers['Authorization'] = 'Bearer ' + token
                req = urllib.request.Request(base + path, data=json.dumps(data).encode() if data is not None else None, headers=headers)
                try:
                    response = urllib.request.urlopen(req, timeout=10)
                except urllib.error.HTTPError as error:
                    response = error
                with response:
                    body = response.read()
                    assert response.status == expected, (path, response.status, body)
                    return body
            deadline = time.monotonic() + 30
            while True:
                try:
                    assert json.loads(request('/readyz'))['status'] == 'ready'
                    break
                except (OSError, urllib.error.URLError):
                    if process.poll() is not None or time.monotonic() > deadline:
                        raise RuntimeError('API did not become ready')
                    time.sleep(0.2)
            login = json.loads(request('/api.auth/login', {'account': '13800000001', 'password': environment['BOOTSTRAP_PASSWORD'], 'device_id': 'smoke-device'}))
            token = login['data']['access_token']
            assert json.loads(request('/api.user/info'))['data']['nickname'] == 'smoke'
            assert json.loads(request('/api.source.goods/import', {'rows': [{'offer_id': 'smoke-sku', 'source_price': '12.34', 'platform': '1688'}]}))['data']['imported'] == 1
            assert json.loads(request('/api.source.goods/lists'))['data']['total'] == 1
            workbook = request('/api.product.online/export', {})
            with zipfile.ZipFile(io.BytesIO(workbook)) as archive:
                assert 'xl/workbook.xml' in archive.namelist()
            request('/api.product.online/update_stock', {'ids': [999999], 'stock': 5}, expected=403)
            assert b'http_request_duration_seconds' in request('/metrics')
            assert json.loads(request('/openapi.json'))['openapi'] == '3.1.0'
            print('PASS: real process readiness, login, tenant profile, import/list, XLSX export, ownership denial, metrics, OpenAPI')
        finally:
            process.terminate()
            try:
                process.wait(timeout=10)
            except subprocess.TimeoutExpired:
                process.kill()
                process.wait(timeout=5)
