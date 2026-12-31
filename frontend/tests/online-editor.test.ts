import {test} from 'node:test';import assert from 'node:assert/strict';
import {onlineEditorState,buildManualItems} from '../src/manual-listing.ts';
Object.assign(globalThis,{location:{origin:'http://localhost'}});
test('online editor restores full card with units and nested attributes without changing offer',()=>{
 const state=onlineEditorState({name:'Товар',offer_id:'EXISTING',description_category_id:10,type_id:20,price:'199',old_price:'250',weight:1.5,weight_unit:'kg',depth:20,width:15,height:10,dimension_unit:'cm',primary_image:'https://example.com/a.jpg',images:['https://example.com/a.jpg','https://example.com/b.jpg'],attributes:[{id:4191,values:[{value:'Описание'}]},{id:85,values:[{dictionary_value_id:1,value:'Brand'}]}],complex_attributes:[{attributes:[{id:21841,complex_id:100001,values:[{value:'https://example.com/v.mp4'}]}]}]}, {source_url:'https://example.com/source',source_price:'10'});
 assert.equal(state.form.weight,1500);assert.equal(state.form.depth,200);assert.equal(state.variants[0].offer_id,'EXISTING');assert.equal(state.variants[0].images.split('\n').length,2);
 const item=buildManualItems(state.form,state.variants,state.attributes,[{id:85,is_required:true}])[0];
 assert.equal(item.offer_id,'EXISTING');assert.equal(item.complex_attributes[0].attributes[0].id,21841);assert.equal(item.attributes.find((a:any)=>a.id===4191).values[0].value,'Описание');
});
