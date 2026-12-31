import test from 'node:test';
import assert from 'node:assert/strict';
import {categoryChoices,buildManualItems,pddCollectionVariants} from '../src/manual-listing.ts';
Object.assign(globalThis,{location:{origin:'http://localhost'}});
const form={name:'Товар',category_id:'123',type_id:'456',weight:100,depth:10,width:20,height:30,description:'Описание',source_url:'private-source'};
const variants=[{offer_id:'A',price:'99',images:'https://example.com/a.jpg',barcode:'123',video:'https://example.com/video.mp4',purchase_price:'10',attributes:[{id:100,values:[{value:'red'}]}]},{offer_id:'B',price:'110',old_price:'120',images:'https://example.com/b.jpg',attributes:[{id:100,values:[{value:'blue'}]}]}];
test('PDD collected SKUs retain each main image and source price without inventing sale prices',()=>{
 const row={platform:'pdd',item_id:'962151955433',price:'14.85',detail_json:{currency:'CNY',images:['https://img.example/main.jpg','https://img.example/side.jpg'],skus:[{id:'sku-black',name:'黑色',price:'14.85',image:'https://img.example/black.jpg'},{id:'sku-white',name:'白色',price:'15.00',image:'https://img.example/white.jpg'}]}};
 const result=pddCollectionVariants(row);assert.equal(result.length,2);
 assert.equal(result[0]!.source_sku_id,'sku-black');assert.equal(result[1]!.name,'白色');
 assert.equal(result[1]!.images.split('\n')[0],'https://img.example/white.jpg');assert.equal(result[1]!.purchase_price,'15.00');assert.equal(result[1]!.price,'');
 assert.notEqual(result[0]!.offer_id,result[1]!.offer_id);assert.deepEqual(pddCollectionVariants({...row,platform:'1688'}),[]);
 assert.equal(pddCollectionVariants({...row,detail_json:{images:[],currency:'CNY'}}).length,1);
});
test('category tree pairs product types with real parent category, excludes disabled nodes',()=>{
 assert.deepEqual(categoryChoices([{description_category_id:1,category_name:'汽车',children:[{description_category_id:2,category_name:'配件',children:[{type_id:3,type_name:'按钮'},{type_id:4,type_name:'无效',disabled:true}]}]}]),[{value:'2:3',label:'汽车 / 配件 / 按钮',category_id:'2',type_id:'3'}]);
});
test('variants preserve individual prices, images, attributes and documented video envelope without private metadata',()=>{
 const result=buildManualItems(form,variants,[{id:100,values:[{value:'common'}]},{id:85,values:[{dictionary_value_id:7,value:'Brand'}]}],[{id:85,name:'品牌',is_required:true},{id:100,name:'颜色',is_required:true}]);
 assert.equal(result.length,2);assert.equal(result[0]!.price,'99');assert.equal(result[1]!.images[0],'https://example.com/b.jpg');assert.equal(result[1]!.attributes.find((a:any)=>a.id===100).values[0].value,'blue');assert.equal(result[0]!.complex_attributes[0].attributes[0].id,21841);assert.equal(result[0]!.barcode,'123');assert.equal(result[0]!.source_url,undefined);assert.equal(result[0]!.purchase_price,undefined);
});
test('incomplete or duplicate variants and missing required attributes fail before submission',()=>{
 assert.throws(()=>buildManualItems(form,variants,[],[{id:85,name:'品牌',is_required:true}]),/品牌/);
 assert.throws(()=>buildManualItems(form,[variants[0]!,{...variants[1],offer_id:'A'}],[],[{id:100}]),/货号/);
 assert.throws(()=>buildManualItems(form,[{...variants[0],price:'0'}],[],[{id:100}]),/售价/);
 assert.throws(()=>buildManualItems(form,variants,[],[]),/读取属性/);
});
