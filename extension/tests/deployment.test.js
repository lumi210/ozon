import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import { DEFAULT_ERP } from '../shared.js';
test('published extension can connect to the production ERP without opening settings',()=>{
 const manifest=JSON.parse(fs.readFileSync(new URL('../manifest.json',import.meta.url),'utf8'));
 const pattern=DEFAULT_ERP+'/*';
 assert.equal(DEFAULT_ERP,'https://ozon.zunkeglobal.com');
 assert.ok(manifest.host_permissions.includes(pattern));
 assert.ok(manifest.content_scripts.some(script=>script.matches.includes(pattern)&&script.js.includes('content/bridge.js')));
});
