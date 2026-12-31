import test from 'node:test';
import assert from 'node:assert/strict';
import { batchPrices, batchOffers } from '../src/listing-batch.ts';

const rows = [{ id: 1, item_id: '123', price: '221.29', detail: { currency: 'CNY' } }, { id: 2, item_id: '456', price: '238.18', detail: { currency: 'CNY' } }];
test('batch prices multiply original prices without compounding or binary rounding', () => {
  assert.deepEqual(batchPrices(rows, 'CNY', 'multiply', '2', 'price', {}), { 1: '442.58', 2: '476.36' });
  assert.equal(batchPrices([{ ...rows[0]!, price: '1.005' }], 'CNY', 'multiply', '1', 'price', {})[1], '1.01');
  assert.deepEqual(batchPrices(rows, 'CNY', 'fixed', '99.9', 'price', {}), { 1: '99.90', 2: '99.90' });
});
test('batch pricing rejects currency mistakes, invalid amounts and old prices below sale', () => {
  for (const input of ['', '0', '-1', 'NaN', '1e3', '1.23456']) assert.throws(() => batchPrices(rows, 'CNY', 'multiply', input, 'price', {}));
  assert.throws(() => batchPrices(rows, 'RUB', 'multiply', '2', 'price', {}));
  assert.throws(() => batchPrices(rows, '', 'fixed', '99', 'price', {}));
  assert.throws(() => batchPrices(rows, 'CNY', 'fixed', '99', 'old', { 2: '100' }));
  assert.throws(() => batchPrices(rows, 'CNY', 'fixed', '100', 'price', { 1: '99' }));
  assert.equal(batchPrices(rows, 'RUB', 'fixed', '100', 'price', {})[1], '100.00');
});
test('offer prefix is configurable and generated batches are bounded and unique', () => {
  assert.deepEqual(batchOffers(rows, ' shop ', 'abc'), { 1: 'SHOP-123-abc', 2: 'SHOP-456-abc' });
  for (const prefix of ['', '中文', 'A-B', 'TOOLONGPREFIX']) assert.throws(() => batchOffers(rows, prefix, 'abc'));
  assert.throws(() => batchOffers([rows[0]!, { ...rows[1]!, item_id: '123' }], 'OZ', 'abc'));
  assert.throws(() => batchOffers([{ ...rows[0]!, item_id: '1'.repeat(50) }], 'OZ', 'abc'));
});
