import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import vm from 'node:vm';
import {parseHTML} from 'linkedom';
const source=name=>fs.readFileSync(new URL('../content/'+name+'.js',import.meta.url),'utf8');
function fixture({dates=false}={}){
 const {document}=parseHTML('<html><body><div id="app"></div></body></html>');
 document.cookie='sc_company_id=42';
 const report={filter:{period:'monthly'},table:{items:[{sku:'12345',name:'Store LED Sign',soldSum:0,soldCount:0,qtyViewPdp:{locked:true,value:555},token:'must-not-export'}]}};
 if(dates)report.filter.dateRange={from:'2026-12-01',to:'2026-12-17'};
 const premium=Object.freeze({isPremiumSeller:false,isPremiumLiteSeller:false,subscription:'FREE'});
 const store={state:{analytics:{premium,graphs:{graphsV3:report}},authorization:{token:'secret'}},dispatch(){throw Error('No seller requests or store actions permitted')}};
 document.querySelector('#app').__vue__={$store:store};
 let listener;const timers=[];
 const handlers=[],controls=[];
 const window={addEventListener:(_n,fn)=>handlers.push(fn),postMessage(data,origin){controls.push(data);for(const fn of handlers)fn({source:window,origin,data});},fetch(){throw Error('No seller requests allowed')}};
 class XHR{open(){}send(){}setRequestHeader(){}}
 const context=vm.createContext({window,document,location:new URL('https://seller.lotmi.cn/app/analytics/graphs'),URL,Date,Headers,Request,XMLHttpRequest:XHR,setInterval:fn=>(timers.push(fn),timers.length),clearInterval(){},chrome:{runtime:{id:'test',getManifest:()=>({version:'1.9.24'}),sendMessage:async()=>({ok:true,data:{enabled:false}}),onMessage:{addListener:fn=>listener=fn}}}});
 for(const name of ['eye-report','eye-capture','parser','ozon-data','seller-data'])vm.runInContext(source(name),context);
 const read=()=>new Promise(resolve=>listener({type:'READ_EYE',company:'42'},{id:'test'},resolve));
 return{document,store,report,context,controls,read,tick:()=>timers.forEach(fn=>fn()),toggle:()=>document.getElementById('ozon-erp-eye-toggle').click()};
}
test('free seller account records already loaded table without custom dates, requests or Premium changes',async()=>{
 const f=fixture();f.toggle();
 const result=await f.read();
 assert.equal(result.ok,true);
 assert.equal(result.data.items[0].ordered_amount,0);
 assert.equal(result.data.items[0].card_views,undefined);
 assert.equal(result.data.period,'platform');
 assert.equal(result.data.date_from,'');
 assert.equal(result.data.date_to,'');
 assert.equal(result.data.complete,false);
 assert.equal(f.store.state.analytics.premium.subscription,'FREE');
 assert.match(f.document.getElementById('ozon-erp-eye-status').textContent,/平台当前周期/);
 assert.equal(JSON.stringify(f.controls).includes('must-not-export'),false);
 assert.equal(JSON.stringify(f.controls).includes('secret'),false);
});

test('loading tables and company changes cannot become fresh snapshots',async()=>{
 const f=fixture();f.report.loading=true;f.toggle();assert.equal((await f.read()).ok,false);
 f.report.loading=false;f.tick();assert.equal((await f.read()).ok,true);
 f.document.cookie='sc_company_id=43';
 const count=f.controls.filter(m=>m.phase==='result').length;
 f.report.table.items[0].soldSum=999;f.tick();
 assert.equal(f.controls.filter(m=>m.phase==='result').length,count);
 assert.equal((await f.read()).ok,false);
});
test('conflicting current and comparison ranges are kept undated rather than guessed',async()=>{
 const f=fixture({dates:true});f.report.compareRange={from:'2026-11-01',to:'2026-11-17'};f.toggle();
 const r=await f.read();assert.equal(r.data.period,'platform');assert.equal(r.data.date_from,'');
});
test('default range can have exact dates even when custom controls are locked',async()=>{
 const f=fixture({dates:true});f.toggle();const result=await f.read();
 assert.equal(result.data.date_from,'2026-12-01');
 assert.equal(result.data.date_to,'2026-12-17');
 assert.equal(result.data.period,'custom');
});
test('loaded report does not export other analytics modules or operate outside own-product graphs',()=>{
 const f=fixture();
 vm.runInContext('location.pathname="/app/analytics/what-to-sell"',f.context);
 assert.equal(vm.runInContext('OzonERPEyeReport.readLoaded()',f.context),null);
});

