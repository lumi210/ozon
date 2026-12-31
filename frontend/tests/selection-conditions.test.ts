import test from 'node:test';
import assert from 'node:assert/strict';
import {conditionQuery,metric,ozonProductLink} from '../src/selection-conditions.ts';
test('condition filter keeps explicit zero and growth over 100, and rejects invalid ranges',()=>{
 assert.deepEqual(conditionQuery({sales_min:'0',growth_min:'999',keyword:' маска '},['FBS','rFBS'],false),{sales_min:'0',growth_min:'999',keyword:'маска',fulfillments:'FBS,rFBS'});
 for(const filter of [{rating_min:'6'},{sales_min:'-1'},{sales_min:'2',sales_max:'1'},{growth_min:'NaN'},{return_cancel_rate_max:'101'}])assert.throws(()=>conditionQuery(filter,[],false));
 assert.equal(metric(null),'—');assert.equal(metric(0,'%'),'0%');
});
test('product navigation preserves only the matching safe Ozon product route',()=>{
 assert.equal(ozonProductLink({sku:'12345',title:'lamp',url:'https://www.ozon.ru/product/lamp-12345/'}),'https://www.ozon.ru/product/lamp-12345/');
 for(const url of ['javascript:alert(1)','https://evil.test/product/12345/','https://www.ozon.ru/product/23456/','https://www.ozon.ru@evil.test/product/12345/'])assert.equal(ozonProductLink({sku:'12345',title:'lamp',url}),'https://www.ozon.ru/product/12345/');
});
