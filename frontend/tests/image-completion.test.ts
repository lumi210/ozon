import test from 'node:test';
import assert from 'node:assert/strict';
import {imageCompletionPlan,appendImageCompletion,imageCompletionRetryPlan,type ImageCompletionResult} from '../src/product-images.ts';
const rows=Array.from({length:6},(_,i)=>({id:'original-'+i,url:'https://example.com/'+i+'.png'}));
const generated=[{id:'new-a',url:'https://example.com/new-a.png'},{id:'new-b',url:'https://example.com/new-b.png'}];
const cap={operations:{image_redraw:true},fees:{image_redraw:12},balance:24};
test('completion charges for exactly the missing images and requires existing references',()=>{
 assert.deepEqual(imageCompletionPlan(rows,cap),{count:2,unit:12,total:24});
 assert.equal(imageCompletionPlan(rows.slice(0,1),{...cap,balance:84}).count,7);
 assert.throws(()=>imageCompletionPlan([],cap),/参考图/);
 assert.throws(()=>imageCompletionPlan([...rows,...generated],cap),/无需补图/);
 assert.throws(()=>imageCompletionPlan(rows,{...cap,balance:23}),/余额不足/);
 assert.throws(()=>imageCompletionPlan(rows,{...cap,operations:{image_redraw:false}}),/后台配置/);
 assert.throws(()=>imageCompletionPlan(rows,{...cap,fees:{}}),/费率/);
 assert.equal(imageCompletionPlan(rows,{...cap,fees:{image_redraw:0},balance:0}).total,0);
});

const retryResults:ImageCompletionResult[]=[
 {id:'9007199254740993',key:'slot-7',url:generated[0]!.url,status:'success',error:'',fee:12},
 {id:'9007199254740994',key:'slot-8',url:'',status:'failed',error:'HTTP 400',fee:12},
];
test('completion retries only failed IDs at their original fees and preserves already applied successes',()=>{
 const expected={ids:['9007199254740994'],count:1,total:12};
 assert.deepEqual(imageCompletionRetryPlan(rows,rows,retryResults,[]),expected);
 assert.deepEqual(imageCompletionRetryPlan([...rows,generated[0]!],rows,retryResults,['slot-7']),expected);
 assert.deepEqual(imageCompletionRetryPlan(rows,rows,retryResults.map(r=>({...r,fee:0})),[]),{...expected,total:0});
 assert.equal(retryResults[0]!.status,'success');
 assert.equal(retryResults[1]!.status,'failed');
});

test('completion retry rejects stale references, insufficient gallery space and unverifiable charges',()=>{
 assert.throws(()=>imageCompletionRetryPlan(rows.slice(1),rows,retryResults,[]),/参考图片已变化/);
 assert.throws(()=>imageCompletionRetryPlan([...rows,{id:'manual',url:'https://example.com/manual.png'}],rows,retryResults,[]),/超过8张/);
 assert.throws(()=>imageCompletionRetryPlan(rows,rows,[retryResults[0]!],[]),/没有可重试/);
 assert.throws(()=>imageCompletionRetryPlan(rows,rows,retryResults.map(r=>({...r,fee:NaN})),[]),/费用/);
 assert.throws(()=>imageCompletionRetryPlan(rows,rows,retryResults.map(r=>({...r,fee:-1})),[]),/费用/);
 assert.throws(()=>imageCompletionRetryPlan(rows,rows,retryResults.map(r=>({...r,id:'undefined'})),[]),/失败项/);
 assert.throws(()=>imageCompletionRetryPlan(rows.slice(0,5),rows.slice(0,5),[...retryResults,retryResults[1]!],[]),/失败项/);
});
test('completion appends successes preserving original main and order, including partial application',()=>{
 const partial=appendImageCompletion(rows,rows,generated.slice(0,1));
 const result=appendImageCompletion(partial,rows,generated.slice(1));
 assert.deepEqual(result,[...rows,...generated]);
 assert.equal(rows.length,6);assert.equal(result[0],rows[0]);
 assert.deepEqual(appendImageCompletion([...rows].reverse(),rows,generated).slice(0,6),[...rows].reverse());
});
test('completion refuses stale references, duplicate output, unsafe URLs and overfilling a changed gallery',()=>{
 assert.throws(()=>appendImageCompletion(rows.slice(1),rows,generated),/已变化/);
 assert.throws(()=>appendImageCompletion([{...rows[0]!,url:'https://example.com/edited.png'},...rows.slice(1)],rows,generated),/已变化/);
 assert.throws(()=>appendImageCompletion([...rows,{id:'manual',url:'https://example.com/manual.png'}],rows,generated),/超过8张/);
 assert.throws(()=>appendImageCompletion(rows,rows,[rows[0]!]),/已经添加/);
 assert.throws(()=>appendImageCompletion(rows,rows,[{id:'new',url:'javascript:alert(1)'}]),/无效/);
 assert.throws(()=>appendImageCompletion(rows,rows,[]),/请选择/);
});
