import test from 'node:test';
import assert from 'node:assert/strict';
import {isBrandDictionaryAttribute,rankDictionaryValues} from '../src/listing-attribute-search.ts';

test('brand dictionaries identify localized platform brand labels',()=>{
 assert.equal(isBrandDictionaryAttribute({name:'品牌'}),true);
 assert.equal(isBrandDictionaryAttribute({name:'Бренд'}),true);
 assert.equal(isBrandDictionaryAttribute({name:'Brand'}),true);
 assert.equal(isBrandDictionaryAttribute({name:'海关编码'}),false);
});

test('brand dictionary puts an actual platform no-brand entry first on initial open',()=>{
 const rows=[{id:3,value:'Спентр'},{id:4,value:'Akenori'},{id:5,value:'Нет бренда'},{id:6,value:'Без бренда'}];
 assert.deepEqual(rankDictionaryValues(rows,'',true).map(row=>row.value),['Нет бренда','Без бренда','Спентр','Akenori']);
 assert.deepEqual(rankDictionaryValues(rows,'нет бренда',true).map(row=>row.value),['Нет бренда','Без бренда','Спентр','Akenori']);
});

test('customs code search prioritizes exact and prefix dictionary results and removes duplicate IDs',()=>{
 const rows=[{id:1,value:'3917400009 - fittings'},{id:2,value:'8708299009'},{id:3,value:'870829 - other parts'},{id:2,value:'8708299009'}];
 assert.deepEqual(rankDictionaryValues(rows,'8708299009').map(row=>row.id),[2,1,3]);
 assert.deepEqual(rankDictionaryValues(rows,'870829').map(row=>row.id),[2,3,1]);
});
