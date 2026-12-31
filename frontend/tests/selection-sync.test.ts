import test from 'node:test';import assert from 'node:assert/strict';import {syncSelection,selectionCategoryOptions,selectionSyncScopes,type SelectionHistory} from '../src/selection-sync.ts';
const categoryTree=[{id:'10',name:'家居'},{id:'20',name:'收纳',parent_id:'10'},{id:'30',name:'收纳盒',parent_id:'20'},{id:'31',name:'衣架',parent_id:'20'},{id:'40',name:'电子'},{id:'50',name:'手机',parent_id:'40'}];
test('reopening resumes the active page, skips finished scopes and reads the remaining children',async()=>{
 const history:SelectionHistory={count:100,active_scope:'20',import_mode:'replace',batch_ended:false,scope_progress:{'10':{next_offset:1000,finished:true,limited:true},'20':{next_offset:50,finished:false,limited:true},'30':{next_offset:100,finished:true,limited:false}}};
 const calls:any[]=[],modes:string[]=[];let count=100;
 const result=await syncSelection({scopes:[categoryTree[0]],categories:categoryTree,history,mode:'continue',read:async(id,offset)=>{calls.push([id,offset]);return {items:[{}],has_more:false}},save:async data=>{modes.push(data.mode);return {count:++count,added_count:1,updated_count:0}},stopped:()=>false,progress:()=>{},pause:async()=>{}});
 assert.deepEqual(calls,[['20',50],['31',0]]);assert.deepEqual(modes,['replace','merge']);assert.equal(result.skipped,2);assert.equal(result.added,2);assert.equal(result.count,102);
});
test('finished ranges are not downloaded again; explicit refresh still reads and reports duplicates',async()=>{
 const history:SelectionHistory={count:100,scope_progress:{'10':{next_offset:100,finished:true,limited:false}}};let reads=0;
 const options={scopes:[categoryTree[0]],categories:categoryTree,history,read:async()=>{reads++;return {items:[{}],has_more:false}},save:async()=>({count:100,added_count:0,updated_count:1}),stopped:()=>false,progress:()=>{},pause:async()=>{}};
 const resumed=await syncSelection({...options,mode:'continue'});assert.equal(reads,0);assert.equal(resumed.added,0);assert.match(resumed.warnings.join(),/暂无未读范围/);
 const refreshed=await syncSelection({...options,mode:'merge'});assert.equal(reads,1);assert.equal(refreshed.added,0);assert.equal(refreshed.updated,1);
});
test('custom category selection reads only chosen branches, with no parent-child duplicate requests',async()=>{
 const scopes=selectionSyncScopes(categoryTree,'selected',['30','20','50','20']);
 assert.deepEqual(scopes.map(c=>c.id),['20','50']);
 const calls:string[]=[];
 await syncSelection({scopes,mode:'merge',read:async id=>{calls.push(id);return {items:[{}],has_more:false}},save:async()=>({count:calls.length}),stopped:()=>false,progress:()=>{},pause:async()=>{}});
 assert.deepEqual(calls,['20','50']);
 assert.deepEqual(selectionSyncScopes(categoryTree,'selected',['30','31']).map(c=>c.id),['30','31']);
 assert.deepEqual(selectionSyncScopes(categoryTree,'selected',['30','10','20']).map(c=>c.id),['10']);
});
test('custom selection never falls back to all categories when empty or stale',()=>{
 assert.deepEqual(selectionSyncScopes(categoryTree,'selected'),[]);
 assert.deepEqual(selectionSyncScopes(categoryTree,'selected',['old-company-category']),[]);
 assert.deepEqual(selectionSyncScopes(categoryTree,'expanded').map(c=>c.id),['10','40']);
 assert.deepEqual(selectionSyncScopes([],'quick'),[{id:'',name:'全类目热门商品'}]);
});
test('category sync crosses 1000 items, merges later scopes and stops at the source boundary',async()=>{
 const calls:any[]=[],saved:any[]=[];let count=0;const result=await syncSelection({scopes:[{id:'a',name:'甲'},{id:'b',name:'乙'}],mode:'replace',read:async(scope,offset)=>{calls.push([scope,offset]);return {scope,offset,items:Array(50).fill({}),has_more:offset<950,source_limited:true}},save:async data=>{saved.push(data);count+=50;return {count}},stopped:()=>false,progress:()=>{},pause:async()=>{}});
 assert.equal(result.count,2000);assert.equal(result.capped,2);assert.equal(calls.length,40);assert.ok(saved.slice(0,20).every(x=>x.mode==='replace'));assert.ok(saved.slice(20).every(x=>x.mode==='merge'));
});
test('empty first scope does not consume replace mode; cancellation preserves finished pages',async()=>{const modes:string[]=[];let stop=false;const result=await syncSelection({scopes:[{id:'empty',name:'空'},{id:'a',name:'甲'},{id:'b',name:'乙'}],mode:'replace',read:async scope=>({items:scope==='empty'?[]:[{}],has_more:true}),save:async data=>{modes.push(data.mode);stop=true;return {count:1}},stopped:()=>stop,progress:()=>{},pause:async()=>{}});assert.deepEqual(modes,['replace']);assert.equal(result.stopped,true);assert.equal(result.count,1);});
test('level two and three filters follow their selected parent',()=>{const paths=[{category1:'家居',category2:'收纳',category3:'箱子'},{category1:'家居',category2:'灯具',category3:'台灯'},{category1:'电子',category2:'手机',category3:'智能机'}];assert.deepEqual(selectionCategoryOptions(paths,{category1:'家居',category2:'收纳'},3),[{value:'箱子',label:'箱子'}]);});
test('out-of-range rate warnings accumulate across saved pages and survive cancellation',async()=>{
 for(const cancel of [false,true]){
  let pages=0,stop=false;const progress:string[]=[];
  const result=await syncSelection({scopes:[{id:'10',name:'家居'}],mode:'merge',read:async(_scope,offset)=>({items:[{sku:String(10000+offset)}],has_more:offset===0}),save:async()=>{pages++;if(cancel)stop=true;return {count:pages,omitted_rate_count:pages}},stopped:()=>stop,progress:text=>progress.push(text),pause:async()=>{}});
  assert.equal(result.pages,cancel?1:2);assert.equal(result.stopped,cancel);
  assert.deepEqual(result.warnings,[`平台返回 ${cancel?1:3} 个超出0–100%的比例值，已按缺失保存；商品及链接已保留`]);
  assert.match(progress.at(-1)||'',/比例值按缺失保存/);
 }
});
test('capped parent categories expand recursively and merge overlapping SKUs beyond 1000',async()=>{
 const ranges:Record<string,[number,number]>={'10':[0,1000],'20':[500,1000],'30':[1000,700],'31':[1700,300],'50':[3000,2]};
 const calls:[string,number][]=[],saves:any[]=[],skus=new Set<string>(),progress:string[]=[];
 const result=await syncSelection({scopes:selectionSyncScopes(categoryTree,'selected',['10','20','50']),categories:categoryTree,mode:'replace',
  read:async(id,offset)=>{calls.push([id,offset]);const [start,total]=ranges[id];return {scope:id,offset,source_total:total,source_limited:total>=1000,has_more:offset+50<total,items:Array.from({length:Math.min(50,total-offset)},(_,i)=>({sku:String(10000+start+offset+i)}))}},
  save:async data=>{saves.push(data);if(data.mode==='replace'&&data.offset===0)skus.clear();for(const item of data.items)skus.add(item.sku);return {count:skus.size}},
  stopped:()=>false,progress:text=>progress.push(text),pause:async()=>{},
 });
 assert.equal(result.count,2002);assert.equal(result.expanded,2);assert.equal(result.capped,0);assert.equal(result.stopped,false);
 assert.deepEqual(calls.filter(([,offset])=>offset===0).map(([id])=>id),['10','20','30','31','50']);
 assert.ok(saves.filter(data=>data.scope==='10').every(data=>data.mode==='replace'));
 assert.ok(saves.filter(data=>data.scope!=='10').every(data=>data.mode==='merge'));
 assert.ok(progress.some(text=>text.includes('自动继续采集')));
});
test('1000 rows followed by an empty page still expands without source limit metadata',async()=>{
 const starts:string[]=[];let count=0;
 const result=await syncSelection({scopes:[categoryTree[0]],categories:categoryTree,mode:'merge',
  read:async(id,offset)=>{if(offset===0)starts.push(id);return {items:id==='10'&&offset<1000?Array(50).fill({}):[],has_more:true}},
  save:async data=>({count:count+=data.items.length}),stopped:()=>false,progress:()=>{},pause:async()=>{},
 });
 assert.deepEqual(starts,['10','20']);assert.equal(result.expanded,1);assert.equal(result.count,1000);
});
test('uncapped scopes and explicit opt-out keep the requested range',async()=>{
 for(const [sourceTotal,expandCapped] of [[999,true],[1000,false]] as const){
  const starts:string[]=[];
  const result=await syncSelection({scopes:[categoryTree[0]],categories:categoryTree,expandCapped,mode:'merge',
   read:async id=>{starts.push(id);return {items:[{}],source_total:sourceTotal,has_more:false}},save:async()=>({count:1}),stopped:()=>false,progress:()=>{},pause:async()=>{},
  });
  assert.deepEqual(starts,['10']);assert.equal(result.expanded,0);assert.equal(result.capped,sourceTotal===1000?1:0);
 }
});
test('capped leaf and quick mode report the remaining source limit without unrelated requests',async()=>{
 for(const scope of [categoryTree[2],{id:'',name:'全类目热门商品'}]){
  const calls:string[]=[];
  const result=await syncSelection({scopes:[scope],categories:categoryTree,mode:'merge',read:async id=>{calls.push(id);return {items:[{}],source_limited:true,has_more:false}},save:async()=>({count:1}),stopped:()=>false,progress:()=>{},pause:async()=>{}});
  assert.deepEqual(calls,[scope.id]);assert.equal(result.expanded,0);assert.equal(result.capped,1);
 }
});
test('stopping after a capped page prevents all child category requests',async()=>{
 let stop=false;const calls:string[]=[];
 const result=await syncSelection({scopes:[categoryTree[0]],categories:categoryTree,mode:'merge',read:async id=>{calls.push(id);return {items:[{}],source_limited:true,has_more:false}},save:async()=>{stop=true;return {count:1}},stopped:()=>stop,progress:()=>{},pause:async()=>{}});
 assert.deepEqual(calls,['10']);assert.equal(result.stopped,true);assert.equal(result.expanded,0);assert.equal(result.count,1);
});
test('malformed cyclic category data cannot schedule the same scope twice',async()=>{
 const categories=[{id:'10',name:'甲',parent_id:'20'},{id:'20',name:'乙',parent_id:'10'}],calls:string[]=[];
 const result=await syncSelection({scopes:[categories[0]],categories,mode:'merge',read:async id=>{calls.push(id);return {items:[{}],source_limited:true,has_more:false}},save:async()=>({count:calls.length}),stopped:()=>false,progress:()=>{},pause:async()=>{}});
 assert.deepEqual(calls,['10','20']);assert.equal(result.expanded,1);assert.equal(result.capped,1);
});
