"""Create deployment secrets without displaying them or overwriting an existing .env."""
import base64
import secrets
from pathlib import Path

root = Path(__file__).resolve().parents[1]
value = (root / '.env.example').read_text(encoding='utf-8')
keys = {}
for key in ['JWT_SECRET', 'ENCRYPTION_KEY', 'ADMIN_JWT_SECRET']:
    keys[key] = base64.b64encode(secrets.token_bytes(32)).decode()
for key in ['MYSQL_ROOT_PASSWORD', 'MYSQL_PASSWORD', 'ADMIN_MYSQL_ROOT_PASSWORD', 'ADMIN_MYSQL_PASSWORD', 'REDIS_PASSWORD', 'RABBITMQ_PASSWORD', 'PAYMENT_WEBHOOK_SECRET']:
    keys[key] = secrets.token_hex(24)
value = '\n'.join(key + '=' + keys[key] if '=' in line and (key := line.split('=', 1)[0]) in keys else line for line in value.split('\n'))
with (root / '.env').open('x', encoding='utf-8') as output:
    output.write(value)
print('Created backend/.env. Set PUBLIC_URL and CORS_ORIGINS before deploying.')
