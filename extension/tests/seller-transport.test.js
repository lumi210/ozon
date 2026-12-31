import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import vm from 'node:vm';
import {createSellerTransport} from '../seller-transport.js';
function harness({loaded=false,status=200,cookie='sc_company_id=42',deny=false,variant=false,variantStatus=200}={}) {
 const listeners=new Set(),requests=[],injections=[];let version='1.6.2';
 const tab={id:20,url:'https://seller.ozon.ru/app/dashboard'};
 const seller=vm.createContext({URL,Date,AbortSignal,setTimeout,clearTimeout,location:{hostname:'seller.ozon.ru',origin:'https://seller.ozon.ru'},document:{cookie},fetch:async(url,options)=>{requests.push({url,options});if(url.endsWith('/api/v1/search-variant-model'))return {ok:variantStatus===200,status:variantStatus,text:async()=>JSON.stringify({items:[{variant_id:'99',attributes:[{key:'4497',value:'999'}]},{variant_id:'42',attributes:[{key:'4497',value:'150'}]}]})};return {ok:status===200,status,text:async()=>JSON.stringify({items:[{sku:'12345',soldCount:64,soldSum:42500,brand:'без бренда',variantId:variant?'42':undefined,attributes:variant?[]:[{key:'4497',value:'150'}]}]})};},chrome:{runtime:{id:'test',getManifest:()=>({version}),getURL:p=>'chrome-extension://test/'+p,onMessage:{addListener:f=>listeners.add(f),removeListener:f=>listeners.delete(f)}}}});
 const run=files=>files.forEach(file=>vm.runInContext(fs.readFileSync(new URL('../'+file,import.meta.url),'utf8'),seller));
 const browser={tabs:{get:async()=>tab,sendMessage:async(id,msg,options)=>{
  assert.equal(id,20);assert.equal(options.frameId,0);
  if(!listeners.size)throw Error('Receiving end does not exist');
  return new Promise(resolve=>{let accepted=false;for(const listener of listeners)if(listener(msg,{id:'test'},resolve)===true)accepted=true;if(!accepted)resolve(undefined);});
 }},scripting:{executeScript:async options=>{if(deny)throw Error('Missing host permission');injections.push(options);run(options.files);}}};
 const files=['content/parser.js','content/ozon-data.js','content/seller-data.js'];if(loaded)run(files);
 return {transport:createSellerTransport(browser,'1.6.2'),tab,seller,injections,requests,listeners,run:()=>run(files),setVersion:v=>version=v};
}
test('existing seller tab automatically initializes once under concurrent probes and returns real parsed metrics through worker-shaped sender',async()=>{
 const f=harness();const probes=await Promise.all([f.transport.context(f.tab),f.transport.context(f.tab)]);
 assert.equal(probes[0].data.company,'42');assert.equal(f.injections.length,1);assert.equal(f.listeners.size,1);
 const result=await f.transport.metrics(f.tab,'12345','42');assert.equal(result.data.metrics.monthly_sales,64);assert.equal(result.data.metrics.monthly_revenue,42500);assert.equal(result.data.metrics.brand,'unbranded');assert.equal(result.data.metrics.weight_g,150);assert.equal(f.requests.length,1);assert.equal(f.injections.length,1);
 assert.deepEqual(f.injections[0].target,{tabId:20,frameIds:[0]});assert.equal(f.injections[0].world,'ISOLATED');
});
test('seller listener reinjection does not duplicate requests and replaces a prior version listener',async()=>{
 const f=harness({loaded:true});f.run();assert.equal(f.listeners.size,1);
 f.setVersion('1.6.1');f.run();assert.equal(f.listeners.size,1);f.setVersion('1.6.2');
 await f.transport.context(f.tab);assert.equal(f.injections.length,1);assert.equal(f.listeners.size,1);
 await f.transport.metrics(f.tab,'12345','42');assert.equal(f.requests.length,1);
});
test('initialized seller bridge preserves authentication, permission and company errors instead of claiming not installed',async()=>{
 const denied=harness({status:403});const result=await denied.transport.metrics(denied.tab,'12345','42');assert.equal(result.ok,false);assert.match(result.error,/403/);
 const loggedOut=harness({cookie:''});assert.match((await loggedOut.transport.context(loggedOut.tab)).error,/登录/);assert.equal(loggedOut.requests.length,0);
 const switched=harness();await assert.rejects(()=>switched.transport.metrics(switched.tab,'12345','43'),/公司已切换/);assert.equal(switched.requests.length,0);
 const noPermission=harness({deny:true});await assert.rejects(()=>noPermission.transport.context(noPermission.tab),/允许访问/);assert.equal(noPermission.requests.length,0);
 const navigated=harness();navigated.tab.url='https://evil.example/';await assert.rejects(()=>navigated.transport.context(navigated.tab),/地址无效/);assert.equal(navigated.injections.length,0);
});

test('missing analysis weight is fetched by SKU from specifications and matched by variant ID',async()=>{
 const f=harness({variant:true});const result=await f.transport.metrics(f.tab,'12345','42');assert.equal(result.data.metrics.weight_g,150);assert.equal(f.requests.length,2);const request=f.requests[1];assert.equal(request.url,'https://seller.ozon.ru/api/v1/search-variant-model');assert.equal(JSON.parse(request.options.body).name,'12345');assert.equal(request.options.headers['x-o3-company-id'],'42');
 const denied=harness({variant:true,variantStatus:403});const partial=await denied.transport.metrics(denied.tab,'12345','42');assert.equal(partial.ok,true);assert.equal(partial.data.metrics.monthly_sales,64);assert.equal(partial.data.metrics.weight_g,undefined);assert.match(partial.data.weight_error,/403/);
});

test('seller metric requests deduplicate and cache only within the same account/company; forced refresh bypasses cache',async()=>{
 const f=harness();const calls=await Promise.all([f.transport.metrics(f.tab,'12345','42',{account:'A'}),f.transport.metrics(f.tab,'12345','42',{account:'A'})]);assert.equal(calls[0].ok,true);assert.equal(f.requests.length,1);
 await f.transport.metrics(f.tab,'12345','42',{account:'A'});assert.equal(f.requests.length,1);
 await f.transport.metrics(f.tab,'12345','42',{account:'B'});assert.equal(f.requests.length,2);
 await f.transport.metrics(f.tab,'12345','42',{account:'B',force:true});assert.equal(f.requests.length,3);
 f.seller.document.cookie='sc_company_id=43';await assert.rejects(()=>f.transport.metrics(f.tab,'12345','42',{account:'B'}),/公司已切换/);
});

test('permission errors cool down automatic retries but manual retry stays available',async()=>{const f=harness({status:403});assert.equal((await f.transport.metrics(f.tab,'12345','42',{account:'A'})).ok,false);await assert.rejects(()=>f.transport.metrics(f.tab,'23456','42',{account:'A'}),/暂停自动重复读取/);assert.equal(f.requests.length,1);await f.transport.metrics(f.tab,'12345','42',{account:'A',force:true});assert.equal(f.requests.length,2);});
test('unresponsive seller context has a bounded probe and does not remain pending forever',async()=>{
 let messages=0,injections=0;const browser={tabs:{sendMessage:()=>{messages++;return new Promise(()=>{});},get:async()=>({url:'https://seller.ozon.ru/app/'})},scripting:{executeScript:async()=>{injections++;}}};
 const transport=createSellerTransport(browser,'test',{contextTimeout:10});
 await assert.rejects(()=>transport.context({id:3,url:'https://seller.ozon.ru/app/'}),/通信超时/);assert.equal(messages,2);assert.equal(injections,1);
 await assert.rejects(()=>transport.context({id:3,url:'https://seller.ozon.ru/app/'}),/通信超时/);assert.equal(messages,4);
});
