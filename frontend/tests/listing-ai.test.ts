import test from 'node:test';
import assert from 'node:assert/strict';
import {isHashtagAttribute,listingAISource,listingAITagValue,listingAITarget} from '../src/listing-ai.ts';
test('listing AI uses collected facts and current title without images, prices or oversized payloads',()=>{
 const source=listingAISource({name:'靠枕'},[{name:'灰色',price:'99',images:'private'}],[],{title:'床头靠枕',description:'产品说明',attributes:{材质:'棉'}});
 assert.equal(source.original_title,'床头靠枕');assert.deepEqual(source.variants,[{name:'灰色'}]);
 assert.throws(()=>listingAISource({},[],[],{}),/标题/);
 assert.throws(()=>listingAISource({name:'x'},[],[],{attributes:{content:'x'.repeat(28001)}}),/28KB/);
});
test('target guards protect edited fields and store changes while allowing unrelated price changes',()=>{
 const form={name:'靠枕',description:'手动简介',category_id:'1',type_id:'2'},variants=[{key:'a',name:'灰色',price:'99',attributes:[]}];
 const stamp=listingAITarget('title',form,variants,[],'shop');
 assert.equal(stamp,listingAITarget('title',form,[{...variants[0],price:'100'}],[],'shop'));
 assert.notEqual(stamp,listingAITarget('title',{...form,name:'人工新标题'},variants,[],'shop'));
 assert.notEqual(stamp,listingAITarget('title',form,variants,[],'other'));
 assert.notEqual(listingAITarget('category',form,variants,[],'shop'),listingAITarget('category',form,variants,[{id:5,values:[{value:'人工值'}]}],'shop'));
});
test('Russian hashtags fill the actual platform attribute with collection shape preserved',()=>{
 const def={id:77,name:'#主题标签',complex_id:0};const out={attribute_id:77,complex_id:0,tags:['#подушка','#для_спины']};
 assert.equal(isHashtagAttribute(def),true);assert.equal(isHashtagAttribute({name:'标签',dictionary_id:1}),false);
 assert.equal(listingAITagValue(def,out),'#подушка #для_спины');assert.deepEqual(listingAITagValue({...def,is_collection:true},out),out.tags);
 assert.throws(()=>listingAITagValue({...def,id:78},out),/变化/);
 assert.throws(()=>listingAITagValue(def,{...out,tags:['#two words']}),/格式/);
});
