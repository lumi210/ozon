"""Build the initial migration from the supplied SQL without editing the source."""
from pathlib import Path
import re

root = Path(__file__).resolve().parents[2]
target = root / 'backend/migrations'
target.mkdir(exist_ok=True)
sql = (root / 'docs/sql/schema.sql').read_text(encoding='utf-8')
(target / '000001_initial.up.sql').write_text(sql, encoding='utf-8')
tables = re.findall(r'CREATE TABLE `?(\w+)`?\s*\(', sql)
(target / '000001_initial.down.sql').write_text('\n'.join(f'DROP TABLE IF EXISTS `{table}`;' for table in reversed(tables))+'\n', encoding='utf-8')
print('Initial migration:', len(tables), 'tables')
