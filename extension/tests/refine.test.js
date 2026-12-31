import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import vm from 'node:vm';
import {parseHTML} from 'linkedom';
const code=fs.readFileSync(new URL('../content/refine.js',import.meta.url),'utf8');
const item={platform:'1688',item_id:'695240701862',title:'烧烤刷',url:'https://detail.1688.com/offer/695240701862.html',price:'8.5',cover_image:'https://img.example/brush.jpg',detail:{currency:'CNY',images:['https://img.example/brush.jpg'],skus:[{name:'三头刷',price:'10.5',image:'https://img.example/brush.jpg'}]}};
const fixture=()=>{const {document}=parseHTML('<html><body><button id="original">原始商品按钮</button></body></html>');const context=vm.createContext({document,URL,setTimeout,clearTimeout,structuredClone});vm.runInContext(code,context);return {document,refine:context.OzonERPRefine};};
test('refine drafts preserve source CNY and each SKU dimensions without converting sale price',()=>{
 const {refine}=fixture();const rows=refine.variants(item);
 assert.equal(rows[0].source_price,'10.5');assert.equal(rows[0].price,'');
 assert.throws(()=>refine.editor(item,rows,[],item.title),/售价、重量及尺寸/);
 Object.assign(rows[0],{price:'1299',weight:'350',depth:'100',width:'50',height:'60'});
 const state=refine.editor(item,rows,[{url:item.cover_image,applied:'https://erp.example/output.png',include:true}],item.title);
 assert.equal(state.variants[0].price,'1299');assert.equal(state.variants[0].purchase_price,'10.5');assert.equal(state.variants[0].weight,'350');assert.match(state.variants[0].images,/output.png/);
 assert.equal(item.cover_image,'https://img.example/brush.jpg');
});
test('refine opens isolated responsive configuration and shows provider setup without pretending generation works',async()=>{
 const {document,refine}=fixture();const messages=[];
 refine.open(item,async m=>{messages.push(m);return {configured:false,model:'image-fixture',fees:{},shops:[]};});
 await new Promise(r=>setImmediate(r));
 const shadow=document.getElementById('ozon-erp-refine').shadowRoot;
 assert.match(shadow.querySelector('.modal').textContent,/待后台配置/);assert.match(shadow.querySelector('.modal').textContent,/SKU/);
 const generate=[...shadow.querySelectorAll('button')].find(b=>b.textContent==='生成所选图片');assert.equal(generate.disabled,true);
 assert.equal(messages.filter(m=>m.type==='REFINE_RUN').length,0);
 assert.ok(document.getElementById('original'));
});

test('refine displays the separate redraw and translation models returned by the backend',async()=>{
 const {document,refine}=fixture();
 refine.open(item,async()=>({configured:true,model:'legacy-model',models:{image_redraw:'product-redraw-model',image_translate:'text-translation-model'},fees:{},shops:[]}));
 await new Promise(r=>setImmediate(r));
 const text=document.getElementById('ozon-erp-refine').shadowRoot.querySelector('.model').textContent;
 assert.match(text,/主图重绘：product-redraw-model/);assert.match(text,/图片翻译：text-translation-model/);assert.doesNotMatch(text,/legacy-model/);
});

test('category matching accepts a unique specific leaf and refuses ambiguous leaves',()=>{
 const {refine}=fixture();const choices=[{key:'1',name:'宠物 / 宠物烘干袋'},{key:'2',name:'清洁 / 清洁刷'}];
 assert.equal(refine.categoryMatch(choices,'跨境宠物烘干袋猫咪吹毛').key,'1');
 assert.equal(refine.categoryMatch([...choices,{key:'3',name:'其他 / 宠物烘干袋'}],'宠物烘干袋'),null);
 assert.equal(refine.categoryMatch(choices,'未知产品'),null);
});

test('Russian title generation requires fee confirmation, polls and updates SKU title',async()=>{
 const {document,refine}=fixture();let submitted=0;
 refine.open(item,async m=>{if(m.type==='REFINE_CONFIG')return{configured:true,product_configured:true,product_model:'text-model',fees:{refine_goods:4},shops:[]};if(m.type==='REFINE_PREPARE'){submitted++;assert.equal(m.mode,'title');assert.equal(m.expectedFee,'4');return{task_id:'title-task'};}if(m.type==='REFINE_STATUS')return{results:[{status:'success',output:{title:'Щётка для гриля'}}]};return{};});
 await new Promise(r=>setImmediate(r));const shadow=document.getElementById('ozon-erp-refine').shadowRoot;const button=[...shadow.querySelectorAll('button')].find(b=>b.textContent==='AI 生成俄文标题');
 await button.onclick();assert.equal(submitted,0);shadow.querySelector('.text-actions input[type=checkbox]').checked=true;await button.onclick();await new Promise(r=>setImmediate(r));
 assert.equal(submitted,1);assert.equal(shadow.querySelector('input[aria-label=商品标题]').value,'Щётка для гриля');assert.equal(shadow.querySelector('input[aria-label="SKU 1 标题"]').value,'Щётка для гриля');
});

