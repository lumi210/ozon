import test from 'node:test';
import assert from 'node:assert/strict';
import {supplementCategoryPage} from '../src/category-shares.ts';
const targets=Array.from({length:20},(_,i)=>({category_id:i+1,name:'类目'+(i+1),level:3}));
const result=(id:number)=>({items:[{category_id:id,source:{items:[]},brand:{items:[]}}]});
test('a sixth-row error cannot prevent the remaining page from being saved',async()=>{
 const saved:number[]=[],calls:number[]=[];
 const state=await supplementCategoryPage(targets,{read:async row=>{calls.push(Number(row.category_id));if(row.category_id===6)throw Error('平台请求失败（400）');return result(Number(row.category_id));},save:async data=>{saved.push(data.items[0].category_id);},progress:()=>{},cancelled:()=>false,wait:async()=>{}});
 assert.equal(state.processed,20);assert.equal(state.saved,19);assert.equal(state.failures[0]?.category_id,6);assert.equal(saved.at(-1),20);assert.equal(calls.length,20);
});
test('rate limits retry with backoff and preserve partially available responses',async()=>{
 let attempts=0;const waits:number[]=[],saved:any[]=[];
 const state=await supplementCategoryPage(targets.slice(0,2),{read:async row=>{attempts++;return row.category_id===1?{items:[{category_id:1,source:{error:'平台请求失败（429）'},brand:{items:[]}}]}:result(2);},save:async data=>{saved.push(data);},progress:()=>{},cancelled:()=>false,wait:async ms=>{waits.push(ms);}});
 assert.equal(attempts,4);assert.deepEqual(waits,[2000,4000,1000]);assert.equal(state.saved,2);assert.equal(state.failures.length,1);assert.equal(saved[1].items[0].category_id,2);
});
test('company changes stop the batch; cancellation keeps completed rows',async()=>{
 const fatal=await supplementCategoryPage(targets,{read:async()=>{throw Error('卖家公司已切换，请重新选择');},save:async()=>assert.fail(),progress:()=>{},cancelled:()=>false,wait:async()=>{}});
 assert.match(fatal.fatal,/公司已切换/);assert.equal(fatal.processed,1);
 let stop=false;
 const cancelled=await supplementCategoryPage(targets,{read:async row=>result(Number(row.category_id)),save:async()=>{},progress:(state)=>{if(state.processed===2)stop=true;},cancelled:()=>stop,wait:async()=>{}});
 assert.equal(cancelled.saved,2);assert.equal(cancelled.cancelled,true);
});
