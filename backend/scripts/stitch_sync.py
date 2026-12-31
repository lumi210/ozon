"""Read the authorized Stitch project; never persist the API key or download URLs."""
import concurrent.futures
import json
import os
import re
import urllib.request
from html.parser import HTMLParser
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
PROJECT = '10639690261979902214'

def call(name, args):
    body = json.dumps({'jsonrpc': '2.0', 'id': 1, 'method': 'tools/call', 'params': {'name': name, 'arguments': args}}).encode()
    request = urllib.request.Request('https://stitch.googleapis.com/mcp', data=body, headers={
        'X-Goog-Api-Key': os.environ['STITCH_API_KEY'], 'Accept': 'application/json, text/event-stream', 'Content-Type': 'application/json'})
    with urllib.request.urlopen(request, timeout=60) as response:
        result = json.load(response)['result']
    if result.get('isError'):
        raise RuntimeError('Stitch request failed: ' + name)
    return result.get('structuredContent') or json.loads(result['content'][0]['text'])

class VisibleText(HTMLParser):
    def __init__(self):
        super().__init__(); self.parts = []; self.skip = 0
    def handle_starttag(self, tag, attrs):
        if tag in ('style', 'script'): self.skip += 1
    def handle_endtag(self, tag):
        if tag in ('style', 'script'): self.skip -= 1
    def handle_data(self, data):
        if not self.skip and data.strip(): self.parts.append(data.strip())

def screen_info(screen):
    data = call('get_screen', {'name': screen['name']})
    # Some versions return the screen in a wrapper.
    data = data.get('screen', data)
    html = data.get('htmlCode', {})
    text = ''
    if html.get('downloadUrl'):
        with urllib.request.urlopen(html['downloadUrl'], timeout=60) as response:
            code = response.read().decode('utf-8')
        parser = VisibleText(); parser.feed(code); text = '\n'.join(parser.parts)
    elif html.get('name'):
        code = call('download_file', {'name': html['name']}).get('html', '')
        parser = VisibleText(); parser.feed(code); text = '\n'.join(parser.parts)
    return {'name': screen['name'], 'title': data.get('title', screen.get('title', '')), 'text': text, 'description': data.get('description', '')}

if __name__ == '__main__':
    screens = call('list_screens', {'projectId': PROJECT}).get('screens', [])
    with concurrent.futures.ThreadPoolExecutor(max_workers=4) as pool:
        results = list(pool.map(screen_info, screens))
    target = ROOT / 'docs/stitch'; target.mkdir(exist_ok=True)
    (target / 'screens.json').write_text(json.dumps({'project': PROJECT, 'title': 'Doc2UI Generator', 'screens': results}, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    for screen in results:
        print(screen['title'].encode('ascii', 'backslashreplace').decode(), '-', len(screen['text']), 'characters')
