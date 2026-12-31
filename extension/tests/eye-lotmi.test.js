import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import vm from 'node:vm';
import {parseHTML} from 'linkedom';
const settle=()=>new Promise(resolve=>setImmediate(resolve));
const url='https://api.seller.lotmi.cn/api/site/seller-analytics/products/data/v3';
const body=JSON.stringify({filter:{dateRange:{from:'2026-12-10',to:'2026-12-16'}},pagination:{offset:0,limit:50}});
function lotmi(restore=false){
  const {document}=parseHTML('<html><body></body></html>');
  document.cookie='sc_company_id=42';
  const location=new URL('https://seller.lotmi.cn/app/analytics/graphs');
  const listeners=[];
  let receive,response;
  const window={addEventListener:(name,fn)=>listeners.push(fn),postMessage(data,origin){for(const fn of listeners)fn({source:window,origin,data});},fetch:async()=>response};
  class XHR {open(){}setRequestHeader(){}send(){}addEventListener(event,cb){this[event]=cb;}}
  const chrome={runtime:{id:'test',getManifest:()=>({version:'1.9.23'}),sendMessage:async()=>({ok:true,data:{enabled:restore}}),onMessage:{addListener:fn=>receive=fn}}};
  const context=vm.createContext({window,document,location,URL,Headers,Request,XMLHttpRequest:XHR,chrome});
  for(const file of ['eye-capture','parser','ozon-data','seller-data'])vm.runInContext(fs.readFileSync(new URL('../content/'+file+'.js',import.meta.url),'utf8'),context);
  const el=name=>document.getElementById('ozon-erp-eye-'+name);
  return {el,document,read:()=>new Promise(resolve=>receive({type:'READ_EYE',company:'42'},{id:'test'},resolve)),async send(data,status=200,path=url){
    response=new Response(JSON.stringify(data),{status});
    const original=await window.fetch(new URL(path),{method:'POST',body});
    assert.deepEqual(await original.json(),data);
    await settle();
  },xhr(data){const x=new XHR();x.open('POST',url);x.send(body);x.status=200;x.responseType='json';x.response=data;x.loadend();}};
}
test('Lotmi shows progress and permitted metrics, preserves zero, and previews without modifying original response',async()=>{
  const f=lotmi();
  f.el('toggle').click();
  assert.match((await f.read()).error,/尚未收到/);
  await f.send({items:[{sku:'12345',soldSum:0}]},200,url.replace('products','what_to_sell'));
  assert.match(f.el('status').textContent,/等待商品/);
  await f.send({result:{rows:[{product:{sku:'12345',name:'Store LED Sign'},salesFunnel:{position_category:5.2,hits_view_search:20,hits_view_pdp:4,conv_tocart_pdp:'12,5%',cancels:0,returns:{value:0}}}],hasMore:false}});
  assert.match(f.el('status').textContent,/1 件商品 · 漏斗 6\/6/);
  const {data}=await f.read();
  assert.equal(data.items[0].canceled_qty,0);
  assert.equal(data.items[0].returned_qty,0);
  assert.equal(data.date_from,'2026-12-10');
  assert.equal(data.complete,true);
  f.el('preview').click();
  assert.match(f.el('details').textContent,/Store LED Sign/);
  assert.match(f.el('details').textContent,/12.5%/);
  f.el('toggle').click();
  assert.equal(f.el('details').hidden,true);
  assert.equal((await f.read()).ok,false);
});
test('Lotmi distinguishes unavailable funnel values, zero sales, forbidden and malformed responses',async()=>{
  const f=lotmi(true);await settle();
  f.xhr({items:[{sku:'12345',soldSum:0,qtyViewPdp:{locked:true,value:100},convToCartPdp:'***',qtyCanceled:'—'}]});
  assert.match(f.el('status').textContent,/漏斗 0\/6/);
  const row=(await f.read()).data.items[0];
  assert.equal(row.ordered_amount,0);
  assert.equal(row.card_views,undefined);
  await f.send({items:[{sku:'12345',qtyViewPdp:'***'}]});
  assert.match((await f.read()).error,/只收到商品信息/);
  await f.send({},403);
  assert.match(f.el('status').textContent,/403/);
  assert.match((await f.read()).error,/403/);
  await f.send({other:[]});
  assert.match((await f.read()).error,/结构未识别/);
});
