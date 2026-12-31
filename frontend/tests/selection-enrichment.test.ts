import test from 'node:test';import assert from 'node:assert/strict';import {enrichSelection} from '../src/selection-enrichment.ts';
const items=[{sku:'12345'},{sku:'23456'},{sku:'34567'}];
test('first blocked product is counted and explained instead of reporting zero work',async()=>{
 const result=await enrichSelection({items,read:async()=>{throw Error('商品规格读取失败（403）')},save:async()=>{throw Error('must not save')},apply:()=>{},stopped:()=>false,progress:()=>{},pause:async()=>{}});
 assert.equal(result.attempted,1);assert.equal(result.failed,1);assert.equal(result.weighted,0);assert.equal(result.blocked,true);assert.match(result.errors[0],/12345.*403/);
});
test('one SKU failure does not prevent later products, and missing weight is not success',async()=>{
 const applied:string[]=[];
 const result=await enrichSelection({items,read:async sku=>{if(sku==='12345')throw Error('返回SKU不匹配');return {sku,weight_g:sku==='23456'?320:null,warning:sku==='34567'?'平台未提供重量':''}},save:async data=>data,apply:sku=>{applied.push(sku)},stopped:()=>false,progress:()=>{},pause:async()=>{}});
 assert.equal(result.attempted,3);assert.equal(result.failed,1);assert.equal(result.weighted,1);assert.equal(result.missing,1);assert.deepEqual(applied,['23456','34567']);assert.equal(result.errors.length,2);
});
test('cancellation and changed snapshots do not write more products',async()=>{
 let stop=false;const result=await enrichSelection({items,read:async sku=>({sku,weight_g:320}),save:async data=>{stop=true;return data},apply:()=>{},stopped:()=>stop,progress:()=>{},pause:async()=>{}});
 assert.equal(result.attempted,1);assert.equal(result.stopped,true);
 const stale=await enrichSelection({items,read:async sku=>({sku}),save:async()=>{throw Error('快照已变化，请刷新')},apply:()=>{},stopped:()=>false,progress:()=>{},pause:async()=>{}});
 assert.equal(stale.attempted,1);assert.equal(stale.blocked,true);
});
test('blocked full-specification warnings stop repeated requests while preserving partial data',async()=>{
 const result=await enrichSelection({items,read:async sku=>({sku,current_price:100,warning:'完整规格读取失败（403）'}),save:async data=>data,apply:()=>{},stopped:()=>false,progress:()=>{},pause:async()=>{}});
 assert.equal(result.attempted,1);assert.equal(result.missing,1);assert.equal(result.blocked,true);assert.equal(result.failed,0);
});
