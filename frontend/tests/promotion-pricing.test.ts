import test from 'node:test';
import assert from 'node:assert/strict';
import { promotionPrice, promotionDiscount, batchPromotion, initialPromotionSetting, promotionSubmission } from '../src/promotion-pricing.ts';
const products=[{id:1,price:'176',promo_price:'158.40'},{id:2,price:'589',promo_price:'471.20'}];
test('per-product percentage computes distinct exact prices and reverse discounts',()=>{
  assert.equal(promotionPrice(products[0]!, '10'),'158.40');
  assert.equal(promotionPrice(products[1]!, '10'),'530.10');
  assert.equal(promotionDiscount(products[1]!, '530.10'),'10.00');
  assert.equal(promotionPrice({id:3,price:'10.05'},'10'),'9.05');
});

test('synced four-decimal prices initialize a valid visible cent amount',()=>{
  assert.deepEqual(initialPromotionSetting({id:3,price:'66.8000'}),{action_price:'66.80',discount:'0.00',stock:0});
  assert.equal(initialPromotionSetting({id:3,price:'66.8123'}).action_price,'66.81');
  assert.equal(initialPromotionSetting({id:3,price:'100',promo_price:'80.1234'}).action_price,'80.12');
  assert.equal(promotionDiscount({id:3,price:'494.0100'},'247.0100'),'50.00');
  assert.throws(()=>promotionDiscount({id:3,price:'494.01'},'247.011'));
});

test('fixed discounts replace existing source values and multiplication accepts source precision',()=>{
  const synced=[{id:3,price:'100.0000',promo_price:'80.1250'}];
  assert.deepEqual(batchPromotion(synced,'fixed','50'),{3:'50.00'});
  assert.deepEqual(batchPromotion(synced,'multiply','2'),{3:'60.24'});
});

test('cross-page submission identifies the invalid product and normalizes only valid amounts',()=>{
  const rows=[{id:1,offer_id:'PAGE4-A',price:'494.01'},{id:21,offer_id:'PAGE1-B',price:'66.8'}];
  const settings={1:{action_price:'247.01',discount:'50',stock:0},21:{action_price:'66.8000',discount:'0',stock:0}};
  assert.deepEqual(promotionSubmission(rows,settings),[{id:1,action_price:'247.01',stock:0},{id:21,action_price:'66.80',stock:0}]);
  settings[21].action_price='66.801';
  assert.throws(()=>promotionSubmission(rows,settings),/货号 PAGE1-B.*活动价.*2 位小数/);
  settings[21].action_price='66.80';settings[21].stock=1.5;
  assert.throws(()=>promotionSubmission(rows,settings),/货号 PAGE1-B.*库存/);
});
test('batch discounts use synced source discounts without compounding',()=>{
  assert.deepEqual(batchPromotion(products,'fixed','10'),{1:'158.40',2:'530.10'});
  assert.deepEqual(batchPromotion(products,'multiply','2'),{1:'140.80',2:'353.40'});
  for(const value of ['100','-1','NaN','1e2','1.234'])assert.throws(()=>batchPromotion(products,'fixed',value));
  assert.throws(()=>batchPromotion([{id:1,price:'100',min_price:'95'}],'fixed','10'));
  assert.throws(()=>promotionDiscount(products[0]!, '177'));
  assert.throws(()=>promotionDiscount(products[0]!, '0'));
});
