export type Row = Record<string, any>;

export function safeURL(value: unknown): string | undefined {
  if (typeof value !== 'string' || !/^(https?:\/\/|\/(?!\/))/.test(value.trim())) return;
  try { const url = new URL(value, location.origin); if (['http:', 'https:'].includes(url.protocol)) return url.href; } catch {}
}

// Keep platform identifiers as strings: Ozon identifiers can exceed JS's safe integer range.
export function identifier(value: unknown): string {
  const text = String(value ?? '').trim();
  if (!/^[1-9]\d*$/.test(text) || BigInt(text) > 18446744073709551615n) throw new Error('编号须为有效正整数');
  return text;
}

export function skuList(text: string): string[] {
  const values = text.trim().split(/[\s,，;；]+/).filter(Boolean).map(identifier);
  if (!values.length || values.length > 500) throw new Error('请输入 1～500 个 SKU');
  if (new Set(values).size !== values.length) throw new Error('SKU 不能重复');
  return values;
}

export function positive(value: unknown, label: string): string {
  const text = String(value ?? '').trim();
  if (!/^\d+(\.\d{1,4})?$/.test(text) || !Number.isFinite(Number(text)) || Number(text) <= 0) throw new Error(label + '须大于零，最多四位小数');
  return text;
}

export function splitPostings(items: Row[], packs: Row[][]) {
  if (packs.length < 2 || packs.length > 100) throw new Error('拆单需要 2～100 个包裹');
  const source = new Map<string, number>();
  for (const item of items) { const sku = identifier(item.ozon_sku); source.set(sku, (source.get(sku) || 0) + Number(item.quantity)); }
  const used = new Map<string, number>();
  const postings = packs.map(pack => {
    const products = pack.filter(item => Number(item.quantity) > 0).map(item => {
      const product_id = identifier(item.ozon_sku), quantity = Number(item.quantity);
      if (!Number.isSafeInteger(quantity) || quantity < 1 || !source.has(product_id)) throw new Error('包裹商品或数量无效');
      used.set(product_id, (used.get(product_id) || 0) + quantity);
      return { product_id, quantity };
    });
    if (!products.length) throw new Error('每个包裹至少包含一件商品');
    return { products };
  });
  for (const [sku, quantity] of source) if (used.get(sku) !== quantity) throw new Error('每个 SKU 分配的总数量必须等于原订单数量');
  return postings;
}

export function platformChoices(raw: any, key: string): Row[] {
  if (Array.isArray(raw)) return raw;
  for (const value of [raw?.[key], raw?.result?.[key], raw?.returns?.[key], raw?.result]) if (Array.isArray(value)) return value;
  return [];
}

export function refundPayload(row: Row, form: Row, actions: Row[], reasons: Row[]) {
  const action = actions.find(a => String(a.id) === String(form.action_id));
  if (!action) throw new Error('请选择平台当前允许的退货操作');
  const payload: Row = { ids: [row.id], action_id: action.id, remark: String(form.remark || '').trim() };
  if ([-1, -10].includes(Number(action.id))) {
    if (!reasons.some(r => String(r.id) === String(form.rejection_reason_id)) || !payload.remark) throw new Error('请选择拒绝原因并填写说明');
    payload.rejection_reason_id = form.rejection_reason_id;
  }
  if (Number(action.id) === 1020) {
    payload.compensation_amount = positive(form.compensation_amount, '补偿金额');
    if (Number(payload.compensation_amount) > Number(row.amount)) throw new Error('补偿金额不能超过退款金额');
  }
  return payload;
}

export function listingItem(form: Row, attributes: Row[]) {
  const images = String(form.images || '').split(/\r?\n/).map(s => s.trim()).filter(Boolean);
  if (!form.name?.trim() || !form.offer_id?.trim()) throw new Error('请填写商品标题和货号');
  if (!images.length || images.some(url => !/^https?:\/\//.test(url) || !safeURL(url))) throw new Error('请填写有效的商品图片地址，每行一张');
  const price = positive(form.price, '售价');
  const old = String(form.old_price || '').trim();
  if (old && Number(old) !== 0 && Number(positive(old, '划线价')) <= Number(price)) throw new Error('划线价须高于售价');
  const item: Row = { name: form.name.trim(), offer_id: form.offer_id.trim(), description_category_id: identifier(form.category_id), type_id: identifier(form.type_id), price, images, attributes };
  if (old && Number(old) > 0) item.old_price = old;
  for (const key of ['weight', 'depth', 'width', 'height']) {
    const value = Number(form[key]);
    if (!Number.isSafeInteger(value) || value <= 0) throw new Error('重量和长宽高须为正整数');
    item[key] = value;
  }
  item.weight_unit = 'g'; item.dimension_unit = 'mm';
  if (form.description?.trim()) item.attributes = [...attributes.filter(a => String(a.id) !== '4191'), { id: 4191, values: [{ value: form.description.trim() }] }];
  return item;
}
