import test from 'node:test';
import assert from 'node:assert/strict';
import {sellerGroups,chooseSellerGroup,sellerOrigin,SELLER_PATTERNS} from '../seller-routing.js';
const probe=(id,company='42',origin='https://seller.ozon.ru',extra={})=>({tab:{id,url:origin+'/app/dashboard',...extra},context:{company,origin}});
test('several pages for one seller company form one automatic source and prefer active page',()=>{
 const groups=sellerGroups([probe(1),probe(2,'42',undefined,{active:true}),probe(3)]);
 assert.equal(groups.length,1);assert.equal(chooseSellerGroup(groups,'').company,'42');assert.deepEqual(groups[0].tabs.map(t=>t.id),[2,1,3]);
});
test('different companies, sites and browser containers require an explicit choice',()=>{
 const groups=sellerGroups([probe(1),probe(2,'43'),probe(3,'42','https://seller.ozonru.cn'),probe(4,'42',undefined,{cookieStoreId:'other'}),probe(5,'42',undefined,{incognito:true})]);
 assert.equal(groups.length,5);assert.throws(()=>chooseSellerGroup(groups,''),/不同卖家公司/);
 assert.equal(chooseSellerGroup(groups,groups[1].key).company,'43');assert.throws(()=>chooseSellerGroup(groups,'stale'),/已退出或已切换/);
});
test('invalid contexts never become a data source and a stale selected company never falls back',()=>{
 const groups=sellerGroups([probe(1),probe(2,''),probe(3,'42','https://evil.example'),{...probe(4),context:{company:'42',origin:'https://seller.ozonru.cn'}}]);
 assert.equal(groups.length,1);assert.throws(()=>chooseSellerGroup(groups,'old-company'),/重新选择/);assert.throws(()=>chooseSellerGroup([],''),/未找到/);
});
test('Lotmi migrated seller portal is recognized but unrelated domains and lookalikes are rejected',()=>{
 assert.equal(sellerOrigin('https://seller.lotmi.cn/app/analytics'),'https://seller.lotmi.cn');
 assert.equal(sellerOrigin('https://api.seller.lotmi.cn/'),'');
 assert.equal(sellerOrigin('https://seller.lotmi.cn.evil.example/'),'');
 assert.ok(SELLER_PATTERNS.includes('https://seller.lotmi.cn/*'));
 const groups=sellerGroups([probe(8,'6351570','https://seller.lotmi.cn')]);
 assert.equal(groups.length,1);assert.equal(groups[0].origin,'https://seller.lotmi.cn');
});
