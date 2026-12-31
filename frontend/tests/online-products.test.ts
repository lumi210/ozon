import {test} from 'node:test';import assert from 'node:assert/strict';
import {pricePreview,stockShop,stockValue} from '../src/online-products.ts';
test('price preview respects existing strike price and supported modes',()=>{
 const row={price:'100',old_price:'200'};
 assert.deepEqual(pricePreview(row,'rate',1.2),{price:120,old_price:200});
 assert.equal(pricePreview(row,'diff',-10).price,90);
 assert.throws(()=>pricePreview(row,'fixed',250));
 assert.deepEqual(pricePreview(row,'fixed',250,1.5),{price:250,old_price:375});
 assert.throws(()=>pricePreview(row,'diff',-100));
});
test('stock requires one shop and valid integer values',()=>{
 assert.equal(stockShop([{shop_id:'123'},{shop_id:'123'}]),'123');
 assert.throws(()=>stockShop([{shop_id:'123'},{shop_id:'456'}]));
 assert.equal(stockValue('fixed',0),0);assert.equal(stockValue('diff',-50),-50);
 assert.throws(()=>stockValue('fixed',-1));assert.throws(()=>stockValue('fixed',1.5));assert.throws(()=>stockValue('diff',1000000));
});
