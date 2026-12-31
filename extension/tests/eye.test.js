import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import vm from 'node:vm';
const context = vm.createContext({URL, Date});
for (const name of ['parser', 'ozon-data']) vm.runInContext(fs.readFileSync(new URL('../content/' + name + '.js', import.meta.url), 'utf8'), context);
const D = context.OzonERPData;

test('商品透视把卖家分析响应映射为 ERP 指标并保留真实零值', () => {
  const data = {
    period: 'monthly', dateFrom: '2026-11-01', dateTo: '2026-11-28',
    items: [{
      sku: '12345', name: '收纳盒', image: 'https://cdn.example/a.jpg', brand: '无品牌', salesSchema: 'FBS',
      category1: '住宅', category2: '收纳', soldSum: '35 189 ₽', soldSumMinPrice: '41 411 ₽', gmvShare: '12,5%', abc: 'A',
      views: '723', convViewToClick: '2,1%', sessionCountSearch: '94', convToCartSearch: '3,4%', qtySearchToCart: '12',
      convSearchToCard: '5%', qtyViewPdp: '573', convToCartPdp: '8,2%', qtyCart: '47', soldCount: '41', convViewToOrder: '1,2%', rating: '4.9',
      recommendation: '请提高折扣'
    }, { sku: '23456', name: '台灯', soldSum: 0, soldCount: 0 }],
  };
  const result = D.eyeRows(data);
  assert.equal(result.rows.length, 2);
  assert.equal(result.date_from, '2026-11-01');
  const row = result.rows[0];
  assert.equal(row.ordered_amount, 35189);
  assert.equal(row.ordered_amount_min, 41411);
  assert.equal(row.gmv_share, 12.5);
  assert.equal(row.abc, 'A');
  assert.equal(row.total_views, 723);
  assert.equal(row.view_ctr, 2.1);
  assert.equal(row.search_cart_count, 12);
  assert.equal(row.card_views, 573);
  assert.equal(row.card_cart_rate, 8.2);
  assert.equal(row.cart_count, 47);
  assert.equal(row.ordered_qty, 41);
  assert.equal(row.conversion_rate, 1.2);
  assert.equal(row.rating, 4.9);
  assert.equal(row.category, '住宅 / 收纳');
  assert.equal(row.suggestion, '请提高折扣');
  // 平台返回的零要保留为 0，缺失才是未提供。
  assert.equal(result.rows[1].ordered_amount, 0);
  assert.equal(result.rows[1].ordered_qty, 0);
  assert.equal(result.rows[1].card_views, undefined);
  assert.equal(result.rows[1].abc, '');
  assert.ok(result.sample_keys.includes('soldSum'));
});

test('商品透视丢弃无效 SKU 与外部图片，不猜测缺失指标', () => {
  const result = D.eyeRows({ items: [
    { sku: '12', name: '坏SKU' },
    { sku: '34567', name: '盒子', image: 'http://evil/x.jpg', abc: 'Z', unknownMetric: 5 },
  ] });
  assert.equal(result.rows.length, 1);
  assert.equal(result.rows[0].image, '');
  assert.equal(result.rows[0].abc, '');
  assert.equal(result.rows[0].ordered_amount, undefined);
  assert.equal(result.skipped.length, 1);
});

test('非商品分析响应不产生商品行', () => {
  assert.equal(D.eyeRows({ widgets: [] }).rows.length, 0);
  assert.equal(D.eyeRows({}).rows.length, 0);
});
