import test from 'node:test';
import assert from 'node:assert/strict';
import {RANGE_FIELDS,normalizeRule,normalizeRules,evaluateRules,applyRules} from '../collection-rules.js';
const base={name:'杂货跟卖',tag:'001',priority:0,currency:'CNY'};
const item={title:'台灯',price:'40',detail:{currency:'CNY',metrics:{brand:'unbranded',monthly_sales:10,weight_g:800,listing_days:90,follower_count:100}}};
test('screenshot example enforces every specified condition with inclusive bounds',()=>{
 const rule=normalizeRule({...base,brand:'unbranded',autoFavorite:true,color:'#8f3d3d',ranges:{monthly_sales:{min:10},price:{min:40},weight_g:{max:800},listing_days:{max:90},follower_count:{max:100}}});
 const result=applyRules([rule],item);assert.equal(result.result.allowed,true);assert.equal(result.payload.detail.collection_rule.tag,'001');assert.equal(result.payload.detail.collection_rule.auto_favorite,true);assert.equal(item.detail.collection_rule,undefined);
 for(const [key,value] of [['monthly_sales',9],['weight_g',801],['listing_days',91],['follower_count',101]]){const bad=structuredClone(item);bad.detail.metrics[key]=value;assert.equal(evaluateRules([rule],bad).allowed,false);}
});
test('all twenty range fields reject outside values and missing values without treating unknown as zero',()=>{
 assert.equal(RANGE_FIELDS.length,20);
 for(const [key] of RANGE_FIELDS){const rule=normalizeRule({...base,ranges:{[key]:{min:1,max:3}}});const product={price:'2',detail:{currency:'CNY',metrics:{[key]:2}}};assert.equal(evaluateRules([rule],product).allowed,true,key);if(key==='price')product.price='4';else product.detail.metrics[key]=4;assert.equal(evaluateRules([rule],product).allowed,false,key);if(key==='price')product.price='';else delete product.detail.metrics[key];assert.match(evaluateRules([rule],product).reason,/缺少/);}
});
test('priority selects first matching rule, skips incomplete rules, and disabled rules do not filter',()=>{
 const a=normalizeRule({...base,name:'高优先级',priority:5,ranges:{rating:{min:4}}}),b=normalizeRule({...base,name:'低优先级',priority:1});
 assert.equal(evaluateRules([b,a],item).rule.name,'低优先级');assert.equal(evaluateRules([b,a],{...item,detail:{...item.detail,metrics:{rating:5}}}).rule.name,'高优先级');assert.equal(evaluateRules([{...a,enabled:false}],item).rule,null);
});
test('currency mismatches, unknown brand and fulfillment cannot pass constrained rules',()=>{
 const rule=normalizeRule({...base,brand:'unbranded',fulfillment:'FBS',ranges:{price:{min:1}}});
 assert.match(evaluateRules([rule],item).reason,/发货模式/);const p=structuredClone(item);p.detail.metrics.fulfillment='FBS';p.detail.currency='RUB';assert.match(evaluateRules([rule],p).reason,/币种/);p.detail.currency='CNY';delete p.detail.metrics.brand;assert.match(evaluateRules([rule],p).reason,/缺少 品牌/);
});
test('rule validation catches reversed ranges, invalid limits, long names and duplicate IDs',()=>{
 for(const patch of [{name:''},{tag:'1234567'},{priority:1.1},{color:'url(evil)'},{ranges:{rating:{min:6}}},{ranges:{price:{min:4,max:2}}},{ranges:{monthly_sales:{min:0.5}}},{ranges:{card_cart_pct:{max:101}}}])assert.throws(()=>normalizeRule({...base,...patch}));
 const r=normalizeRule(base);assert.throws(()=>normalizeRules([r,r]));
});
test('sales dynamics rules accept decreases and growth over 100 instead of calling them missing',()=>{
 const rule=normalizeRule({...base,ranges:{turnover_pct:{min:-100,max:500}}});
 for(const turnover_pct of [-69.3,0,465])assert.equal(evaluateRules([rule],{detail:{metrics:{turnover_pct}}}).allowed,true);
 const failed=evaluateRules([rule],{detail:{metrics:{turnover_pct:501}}});assert.match(failed.reason,/不在范围/);assert.doesNotMatch(failed.reason,/缺少/);
 const missing=evaluateRules([rule],{detail:{metrics:{turnover_pct:null,turnover_status:'not_provided'}}});assert.match(missing.reason,/平台本周期未提供/);
});
test('seller count scope uses the selected metric and explains an unconfirmed total',()=>{
 const product={detail:{metrics:{visible_seller_count:63}}};
 const total=normalizeRule({...base,ranges:{follower_count:{max:100}}});
 const result=evaluateRules([total],product);assert.equal(result.allowed,false);assert.match(result.reason,/总数未确认.*63/);
 const returned=normalizeRule({...total,followerScope:'returned'});assert.equal(evaluateRules([returned],product).allowed,true);
 assert.equal(evaluateRules([returned],{detail:{metrics:{visible_seller_count:101,follower_count:120}}}).allowed,false);
 assert.equal(evaluateRules([total],{detail:{metrics:{visible_seller_count:63,follower_count:120}}}).allowed,false);
 assert.equal(applyRules([returned],product).payload.detail.collection_rule.criteria.follower_scope,'returned');
});
