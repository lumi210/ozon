import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import {parseHTML} from 'linkedom';
const {document}=parseHTML(fs.readFileSync(new URL('../options.html',import.meta.url),'utf8'));
globalThis.document=document;
const $=id=>document.getElementById(id);
Object.defineProperty($('sellerSource'),'value',{writable:true,value:''});
let hangSources=false;const calls=[],timers=new Map();let next=0;
globalThis.setTimeout=(fn,ms)=>{const id=++next;timers.set(id,{fn,ms});return id;};
globalThis.clearTimeout=id=>timers.delete(id);
globalThis.chrome={runtime:{sendMessage:async msg=>{calls.push(msg.type);if(msg.type==='STATE'||hangSources)return new Promise(()=>{});return {ok:true,data:{context:'A',sources:[],errors:[]}};}}};
await import('../options.js');
const flush=()=>new Promise(resolve=>setImmediate(resolve));
test('stalled STATE does not prevent company controls from binding and loading',async()=>{
 await flush();assert.equal(typeof $('loadSellerSources').onclick,'function');assert.equal(typeof $('save').onclick,'function');assert.ok(calls.includes('GET_SELLER_SOURCES'));assert.match($('sellerSourceStatus').textContent,/识别到 0/);
 for(const [id,t] of [...timers])if(t.ms===8000){timers.delete(id);t.fn();}
 await flush();assert.match($('notice').textContent,/STATE/);assert.equal($('loadSellerSources').disabled,false);
});
test('stalled company discovery shows immediate progress then a bounded error and enables retry',async()=>{
 hangSources=true;const loading=$('loadSellerSources').onclick();assert.match($('sellerSourceStatus').textContent,/正在检查/);assert.equal($('loadSellerSources').disabled,true);
 for(const [id,t] of [...timers])if(t.ms===15000){timers.delete(id);t.fn();}
 await loading;assert.match($('sellerSourceStatus').textContent,/GET_SELLER_SOURCES/);assert.equal($('loadSellerSources').disabled,false);assert.equal($('saveSellerSource').disabled,true);
});
