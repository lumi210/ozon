import test from 'node:test';import assert from 'node:assert/strict';import {readSelectionDetails,createSelectionDetailsReader} from '../selection-details.js';
const payload=(sku,weight,currency='₽')=>({widgetStates:{webProductHeading:{title:'盒子'},webPrice:{price:'100 '+currency},webGallery:{sku,images:[{src:'https://ir.ozone.ru/a.jpg'}]},webCharacteristics:{items:weight?[{name:'Вес с упаковкой, г',values:[{text:String(weight)}]}]:[]}}});
test('specification supplement checks the SKU and reads explicit packaged grams from features',async()=>{let n=0;const result=await readSelectionDetails('12345',async()=>({ok:true,text:async()=>JSON.stringify(payload('12345',n++?320:0))}));assert.equal(result.weight_g,320);assert.equal(result.weight_basis,'package');assert.equal(result.current_price,'100');assert.equal(n,2);});
test('missing weight stays missing; CNY never becomes a RUB price',async()=>{const result=await readSelectionDetails('12345',async()=>({ok:true,text:async()=>JSON.stringify(payload('12345',0,'¥'))}));assert.equal(result.weight_g,null);assert.equal(result.current_price,null);});
test('blocked or mismatched product reads do not return fabricated metrics',async()=>{await assert.rejects(readSelectionDetails('12345',async()=>({ok:false,status:403})),/403/);await assert.rejects(readSelectionDetails('12345',async()=>({ok:true,text:async()=>JSON.stringify(payload('99999',320))})),/SKU/);});
test('existing matching Ozon tab is preferred and scripts run in the isolated main frame',async()=>{
 const calls=[];const tabs=[{id:1,url:'https://www.ozon.ru/',active:true},{id:2,url:'https://www.ozon.ru/product/item-12345/'}];
 const reader=createSelectionDetailsReader({tabs:{query:async()=>tabs,get:async id=>tabs.find(tab=>tab.id===id)},scripting:{executeScript:async options=>{calls.push(options);return options.files?[]:[{frameId:0,result:{ok:true,data:{sku:'12345',weight_g:320}}}]}}});
 const result=await reader('12345');assert.equal(result.weight_g,320);assert.equal(calls.length,2);assert.ok(calls.every(call=>call.target.tabId===2&&call.world==='ISOLATED'));assert.deepEqual(calls[1].args,['12345']);
});
test('tab navigation, platform blocks and mismatched results never merge weights',async()=>{
 for(const state of ['navigated','blocked','wrong']){
  const browser={tabs:{query:async()=>[{id:2,url:'https://www.ozon.ru/'}],get:async()=>({url:state==='navigated'?'https://example.com/':'https://www.ozon.ru/'})},scripting:{executeScript:async options=>options.files?[]:[{frameId:0,result:state==='blocked'?{ok:false,error:'商品规格读取失败（403）'}:{ok:true,data:{sku:'99999',weight_g:320}}}]}};
  await assert.rejects(createSelectionDetailsReader(browser)('12345'),state==='navigated'?/切换/:state==='blocked'?/403/:/SKU/);
 }
});
