import test from 'node:test';
import assert from 'node:assert/strict';
import {parseHTML} from 'linkedom';
import fs from 'node:fs';
import {RANGE_FIELDS} from '../collection-rules.js';
const {document}=parseHTML(fs.readFileSync(new URL('../rules.html',import.meta.url),'utf8'));
globalThis.document=document;globalThis.confirm=()=>true;
for(const select of document.querySelectorAll('select'))Object.defineProperty(select,'value',{writable:true,value:''});
const $=id=>document.getElementById(id);$('editor').showModal=()=>{$('editor').open=true;};$('editor').close=()=>{$('editor').open=false;};
let stored=[];globalThis.chrome={runtime:{sendMessage:async msg=>{
 if(msg.type==='GET_COLLECTION_RULES')return {ok:true,data:{rules:stored,context:'account-A',account:'A'}};
 if(msg.type==='SAVE_COLLECTION_RULES'){assert.equal(msg.context,'account-A');stored=structuredClone(msg.rules);return {ok:true,data:{rules:stored}};}
}}};
await import('../rules.js');await new Promise(r=>setImmediate(r));
test('rule editor contains every screenshot range and saves edits including zero bounds',async()=>{
 $('newRule').onclick();assert.equal($('editor').open,true);assert.equal(document.querySelectorAll('#rangeFields input').length,40);
 $('ruleName').value='杂货跟卖';$('ruleTag').value='001';$('rulePriority').value='5';$('ruleBrand').value='unbranded';$('ruleFavorite').value='yes';$('ruleEnabled').value='yes';$('ruleCurrency').value='CNY';$('ruleFulfillment').value='any';$('useColor').checked=true;$('ruleColor').value='#8f3d3d';$('monthly_sales_min').value='10';$('price_min').value='40';$('weight_g_max').value='800';$('listing_days_max').value='90';$('follower_count_max').value='100';$('rating_min').value='0';
 await $('ruleForm').onsubmit({preventDefault(){}});assert.equal(stored.length,1);assert.equal(stored[0].ranges.rating.min,0);assert.equal(stored[0].ranges.weight_g.max,800);assert.equal(stored[0].autoFavorite,true);assert.equal($('editor').open,false);
 const edit=[...$('rulesList').querySelectorAll('button')].find(b=>b.textContent==='编辑');await edit.onclick();assert.equal($('ruleTag').value,'001');assert.equal($('price_min').value,'40');$('price_max').value='20';await $('ruleForm').onsubmit({preventDefault(){}});assert.match($('ruleError').textContent,/最小值/);assert.equal(stored.length,1);
 for(const [key] of RANGE_FIELDS)assert.ok($(key+'_min')&&$(key+'_max'));
 $('price_max').value='';$('ruleFollowerScope').value='returned';$('turnover_pct_min').value='-69.3';$('turnover_pct_max').value='465';
 assert.equal($('turnover_pct_min').min,'-100');assert.equal($('turnover_pct_max').hasAttribute('max'),false);
 await $('ruleForm').onsubmit({preventDefault(){}});assert.equal(stored[0].followerScope,'returned');assert.equal(stored[0].ranges.turnover_pct.min,-69.3);
 await [...$('rulesList').querySelectorAll('button')].find(b=>b.textContent==='编辑').onclick();assert.equal($('ruleFollowerScope').value,'returned');$('editor').close();
});
test('rule manager persists enable/disable and delete actions',async()=>{
 await [...$('rulesList').querySelectorAll('button')].find(b=>b.textContent==='停用').onclick();assert.equal(stored[0].enabled,false);
 await [...$('rulesList').querySelectorAll('button')].find(b=>b.textContent==='启用').onclick();assert.equal(stored[0].enabled,true);
 await [...$('rulesList').querySelectorAll('button')].find(b=>b.textContent==='删除').onclick();assert.equal(stored.length,0);
});
