"""Create a deterministic, source-only unpacked MV3 distribution."""
import hashlib
import json
from pathlib import Path
import zipfile

root = Path(__file__).resolve().parents[1]
version = json.loads((root / 'manifest.json').read_text(encoding='utf-8'))['version']
files = [p for p in root.iterdir() if p.suffix in {'.js', '.html', '.css'}]
files += [root / 'manifest.json', root / 'README.md']
files += list((root / 'content').glob('*.js')) + list((root / 'icons').glob('*.png'))
files = sorted(set(files), key=lambda p: p.relative_to(root).as_posix())
out = root / 'dist'
out.mkdir(exist_ok=True)
name = f'ozon-erp-extension-{version}.zip'
archive = out / name
with zipfile.ZipFile(archive, 'w', zipfile.ZIP_DEFLATED) as z:
    for path in files:
        entry = zipfile.ZipInfo('extension/' + path.relative_to(root).as_posix(), (2026, 11, 21, 0, 0, 0))
        entry.compress_type = zipfile.ZIP_DEFLATED
        z.writestr(entry, path.read_bytes())
public = root.parent / 'frontend' / 'public' / 'downloads'
public.mkdir(parents=True, exist_ok=True)
(public / name).write_bytes(archive.read_bytes())
digest = hashlib.sha256(archive.read_bytes()).hexdigest()
(out / (name + '.sha256')).write_text(digest + '  ' + name + '\n', encoding='ascii')
print(json.dumps({'archive': str(archive), 'files': len(files), 'bytes': archive.stat().st_size, 'sha256': digest}))
