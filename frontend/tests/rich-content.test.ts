import test from 'node:test';
import assert from 'node:assert/strict';
import {newRichModule,parseRichContent,serializeRichContent,writeRichText,readRichText,richKinds} from '../src/rich-content.ts';
test('rich templates serialize valid image and text widget structures and restore unchanged',()=>{
 const image=newRichModule('billboard');image.node.blocks[0].img.src='https://example.com/product.png';
 writeRichText(image.node.blocks[0],'title','Заголовок');writeRichText(image.node.blocks[0],'text','Описание\nВторая строка');
 const text=newRichModule('text');writeRichText(text.node,'text','Материал: сталь');
 const json=serializeRichContent({version:0.3,custom:'preserve'},[image,text]);const restored=parseRichContent(json);
 assert.equal(restored.modules.length,2);assert.equal(readRichText(restored.modules[0]!.node.blocks[0].title),'Заголовок');assert.deepEqual(JSON.parse(serializeRichContent(restored.root,restored.modules)),JSON.parse(json));assert.equal(restored.root.custom,'preserve');
});
test('unsupported widgets and formatting survive visual round trip',()=>{
 const raw={version:0.3,content:[{widgetName:'raTable',data:{x:1}},{widgetName:'raTextBlock',title:{content:['one'],size:'size5'},text:{items:[{type:'text',content:'bold',bold:true}]}}]};
 const parsed=parseRichContent(JSON.stringify(raw));assert.equal(parsed.modules[0]!.kind,'unknown');assert.deepEqual(JSON.parse(serializeRichContent(parsed.root,parsed.modules)),raw);
 writeRichText(parsed.modules[1]!.node,'title','new\nline');assert.deepEqual(parsed.modules[1]!.node.title.content,['new','line']);
});
test('templates validate missing media and reject active URL protocols',()=>{
 for(const kind of richKinds.filter(k=>k.count)){const m=newRichModule(kind.key);assert.throws(()=>serializeRichContent({},[m]),/图片/);for(const b of m.node.blocks)b.img.src='https://example.com/image.png';assert.doesNotThrow(()=>serializeRichContent({},[m]));}
 const video=newRichModule('video');assert.throws(()=>serializeRichContent({},[video]),/视频/);video.node.sources[0].src='javascript:alert(1)';assert.throws(()=>serializeRichContent({},[video]));video.node.sources[0].src='https://example.com/a.mp4';assert.doesNotThrow(()=>serializeRichContent({},[video]));assert.throws(()=>parseRichContent('{"x":1}'));
});
