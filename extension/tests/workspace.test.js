import test from 'node:test';
import assert from 'node:assert/strict';
import {parseHTML} from 'linkedom';
import fs from 'node:fs';
const {document,window}=parseHTML(fs.readFileSync(new URL('../workspace.html',import.meta.url),'utf8'));
// Linkedom does not implement the browser's writable select.value.
for(const select of document.querySelectorAll('select'))Object.defineProperty(select,'value',{writable:true,value:''});
globalThis.document=document;globalThis.window=window;globalThis.location={hash:'',search:''};
let rows=[],collected=[],scripts=[],failOn=0,permission=true;
const state={connected:true,accountKey:'u1',apiBase:'https://ozon.zunkeglobal.com',version:'1.2.0'};
const tab={id:42,url:'https://shop.example/collections/all',title:'Product list'};
globalThis.chrome={runtime:{sendMessage:async m=>{if(m.type==='STATE')return {ok:true,data:state};if(m.type==='GET_COLLECTION_RULES')return {ok:true,data:{rules:[],context:'test'}};if(m.type==='API')return {ok:true,data:m.path.includes('check_data')?{shops:[],user:{},shop_total:0}:[]};if(m.type==='COLLECT'){if(failOn&&collected.length===failOn)throw Error('network failure');collected.push(m.payload);return {ok:true,data:{id:collected.length}};}return {ok:true};},openOptionsPage:async()=>{}},tabs:{query:async()=>[tab],get:async()=>tab,sendMessage:async()=>({ok:true,data:structuredClone(rows)})},permissions:{contains:async()=>permission,request:async()=>{permission=true;return true;}},scripting:{executeScript:async m=>scripts.push(m)},storage:{local:{get:async()=>({}),set:async()=>{},remove:async()=>{}}}};
await import('../workspace.js');
await new Promise(r=>setImmediate(r));
const $=id=>document.getElementById(id);
const item=n=>({platform:'other',item_id:'url-'+n,title:'商品 '+n,price:'29.99',url:'https://shop.example/products/'+n,cover_image:'',sku_count:1,detail:{currency:'USD',images:[],skus:[],attributes:{}},errors:[]});
test('workspace reads non-detail pages, previews rows and collects only selected items',async()=>{
 $('tab').value='42';rows=[item(1),item(2)];await $('parse').onclick();assert.equal($('pageRows').children.length,2);assert.equal(scripts[0].target.tabId,42);
 const checks=[...document.querySelectorAll('#pageRows input[type=checkbox]')];checks[1].checked=true;await $('collectPage').onclick();assert.equal(collected.length,1);assert.equal(collected[0].item_id,'url-2');assert.match($('pageRows').textContent,/已采集/);
});
test('workspace denies missing website permission and clears stale previews',async()=>{
 permission=false;await $('parse').onclick();assert.match($('notice').textContent,/授权读取/);assert.equal($('pageList').hidden,true);await $('authorize').onclick();assert.equal(permission,true);
});
test('batch validation rejects missing prices before any upload; partial failure retries remaining rows',async()=>{
 rows=[item(3),{...item(4),errors:[{field:'price'}]}];await $('parse').onclick();$('pageAll').checked=true;$('pageAll').onchange();await $('collectPage').onclick();assert.equal(collected.length,1);assert.match($('notice').textContent,/补齐/);
 const field=document.querySelector('input[aria-label="商品价格 2"]');field.value='19.50';field.oninput();failOn=2;await $('collectPage').onclick();assert.equal(collected.length,2);assert.match($('notice').textContent,/已成功采集 1\/2/);
 failOn=0;const remaining=[...document.querySelectorAll('#pageRows input[type=checkbox]')];assert.equal(remaining[0].disabled,true);remaining[1].checked=true;await $('collectPage').onclick();assert.equal(collected.length,3);assert.equal(collected[2].price,'19.50');
});
