import test from 'node:test';
import assert from 'node:assert/strict';
import { identifier, skuList, splitPostings, refundPayload, listingItem, platformChoices } from '../src/workflows.ts';

test('platform identifiers preserve uint64 precision and reject invalid values', () => {
  assert.equal(identifier('9007199254740993'), '9007199254740993');
  assert.deepEqual(skuList('9007199254740993\n123'), ['9007199254740993', '123']);
  for (const value of ['0', '-1', '1e8', '18446744073709551616']) assert.throws(() => identifier(value));
  assert.throws(() => skuList('123,123'));
});

test('split validates every SKU and preserves quantities across packages', () => {
  const items = [{ ozon_sku: '9007199254740993', quantity: 3 }, { ozon_sku: '7', quantity: 1 }];
  const packs = [[{ ozon_sku: '9007199254740993', quantity: 1 }], [{ ozon_sku: '9007199254740993', quantity: 2 }, { ozon_sku: '7', quantity: 1 }]];
  assert.equal(splitPostings(items, packs)[0]!.products[0]!.product_id, '9007199254740993');
  assert.throws(() => splitPostings(items, [packs[0]!, [{ ozon_sku: '7', quantity: 1 }]]));
  assert.throws(() => splitPostings(items, [packs[0]!, []]));
});

test('refund uses current platform actions and validates reason and compensation', () => {
  const row = { id: 1, amount: '100' }, actions = [{ id: -1 }, { id: 1020 }], reasons = [{ id: 5 }];
  assert.throws(() => refundPayload(row, { action_id: 999 }, actions, reasons));
  assert.throws(() => refundPayload(row, { action_id: -1, rejection_reason_id: 5 }, actions, reasons));
  assert.equal(refundPayload(row, { action_id: -1, rejection_reason_id: 5, remark: 'reason' }, actions, reasons).rejection_reason_id, 5);
  assert.throws(() => refundPayload(row, { action_id: 1020, compensation_amount: '100.01' }, actions, reasons));
  assert.equal(refundPayload(row, { action_id: 1020, compensation_amount: '99.50' }, actions, reasons).compensation_amount, '99.50');
});

test('listing rejects invalid prices, images and physical dimensions', () => {
  Object.assign(globalThis, { location: { origin: 'http://localhost' } });
  const form = { name: 'Товар', offer_id: 'A', category_id: '1', type_id: '2', price: '100', images: 'https://example.com/a.jpg', weight: 100, depth: 10, width: 20, height: 30, description: 'Description' };
  const item = listingItem(form, []);
  assert.equal(item.weight_unit, 'g'); assert.equal(item.dimension_unit, 'mm');
  assert.equal(item.attributes[0].id, 4191);
  assert.throws(() => listingItem({ ...form, old_price: '90' }, []));
  assert.throws(() => listingItem({ ...form, images: 'javascript:alert(1)' }, []));
  assert.throws(() => listingItem({ ...form, depth: 0 }, []));
});

test('platform choice envelopes support actual return detail and cancellation shapes', () => {
  assert.deepEqual(platformChoices({ returns: { available_actions: [{ id: -1 }] } }, 'available_actions'), [{ id: -1 }]);
  assert.deepEqual(platformChoices({ result: [{ id: 2 }] }, 'cancel_reasons'), [{ id: 2 }]);
});
