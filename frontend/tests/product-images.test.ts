import test from 'node:test';
import assert from 'node:assert/strict';
import {imageURLs,moveImage,validateImages,replaceSelectedImages,applyImageReplacements,imageBatchPlan,imageTaskItem} from '../src/product-images.ts';
const rows=[{id:'a',url:'https://example.com/a.png'},{id:'b',url:'https://example.com/b.png'},{id:'c',url:'https://example.com/c.png'}];
test('all image URLs remain visible and order is serialized as the platform image order',()=>{
 assert.deepEqual(imageURLs('https://a.com/a.png\nhttps://a.com/b.png\nhttps://a.com/a.png'),['https://a.com/a.png','https://a.com/b.png']);
 const moved=moveImage(rows,'c','a');assert.equal(moved[0]!.id,'c');assert.equal(validateImages(moved),'https://example.com/c.png\nhttps://example.com/a.png\nhttps://example.com/b.png');assert.equal(rows[0]!.id,'a');
});
test('watermark replacement only touches selected images and preserves main and ordering',()=>{
 const replaced=replaceSelectedImages(rows,['b','c'],['https://example.com/b-mark.png','https://example.com/c-mark.png']);assert.deepEqual(replaced.map(i=>i.id),['a','b','c']);assert.equal(replaced[0]!.url,rows[0]!.url);assert.equal(replaced[1]!.url,'https://example.com/b-mark.png');assert.throws(()=>replaceSelectedImages(rows,['a','b'],['https://example.com/a.png']));
});
test('image limits and unsafe links are rejected before confirming',()=>{
 assert.throws(()=>validateImages(Array.from({length:16},(_,i)=>({id:String(i),url:'https://example.com/'+i+'.png'}))),/15/);assert.throws(()=>validateImages([{id:'a',url:'javascript:alert(1)'}]));
});
test('image processing applies chosen successes by identity without changing main order or edited sources',()=>{
 const result=applyImageReplacements([rows[2]!,rows[0]!,rows[1]!],[{id:'b',source:rows[1]!.url,url:'https://example.com/new.png'}]);
 assert.deepEqual(result.map(i=>i.id),['c','a','b']);assert.equal(result[0]!.url,rows[2]!.url);assert.equal(result[2]!.url,'https://example.com/new.png');
 assert.throws(()=>applyImageReplacements(result,[{id:'b',source:rows[1]!.url,url:'https://example.com/old.png'}]),/已变化/);
 assert.throws(()=>applyImageReplacements(rows,[{id:'b',source:rows[1]!.url,url:'javascript:alert(1)'}]),/无效/);
});
test('AI batches use operation readiness and exact real fees before confirming',()=>{
 const cap={operations:{image_translate:true,image_redraw:false},fees:{image_translate:7},balance:14};
 const plan=imageBatchPlan(rows,['c','b'],'image_translate',cap);assert.equal(plan.total,14);assert.deepEqual(plan.rows.map(r=>r.id),['b','c']);
 assert.throws(()=>imageBatchPlan(rows,['a'],'image_redraw',cap),/后台配置/);
 assert.throws(()=>imageBatchPlan(rows,['a'],'image_translate',{...cap,fees:{}}),/费率/);
 assert.throws(()=>imageBatchPlan(rows,['a','b','c'],'image_translate',cap),/余额不足/);
 assert.equal(imageBatchPlan(rows,['a'],'image_translate',{...cap,fees:{image_translate:0},balance:0}).total,0);
});
test('one combined Russian portrait redraw sends one redraw item with Russian target and 3:4 purpose',()=>{
 const item=imageTaskItem(rows[0]!,'image_redraw','ru','',true);
 assert.deepEqual(item,{key:'a',image:'https://example.com/a.png',purpose:'main_3_4',to:'ru'});
 assert.throws(()=>imageTaskItem(rows[0]!,'image_translate','ru','',true),/重绘模型/);
 const plan=imageBatchPlan(rows,['a'],'image_redraw',{operations:{image_redraw:true},fees:{image_redraw:12},balance:12});
 assert.equal(plan.total,12);
});
