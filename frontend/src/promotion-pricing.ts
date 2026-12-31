export type PromotionProduct = { id: string | number; offer_id?: string; price: string | number; promo_price?: string | number; min_price?: string | number };
export type PromotionSetting = { action_price: string; discount: string; stock: number | string | null };
function scaled(value: unknown, digits: number): bigint {
  // Database decimals may contain insignificant trailing zeroes. Keep genuine
  // extra precision invalid without passing money through floating point.
  const raw = String(value ?? '').trim();
  const text = /^\d+\.\d+$/.test(raw) ? raw.replace(/0+$/, '').replace(/\.$/, '') : raw;
  if (text.length > 64) throw Error('输入数值过大');
  if (!new RegExp('^\\d+(?:\\.\\d{1,' + digits + '})?$').test(text)) throw Error('请填写有效非负数，最多 ' + digits + ' 位小数');
  const [whole, part = ''] = text.split('.');
  const result = BigInt(whole!) * 10n ** BigInt(digits) + BigInt(part.padEnd(digits, '0'));
  if (result > 1000000000000n * 10n ** BigInt(digits)) throw Error('输入数值过大');
  return result;
}
const text2 = (n: bigint) => (n / 100n) + '.' + (n % 100n).toString().padStart(2, '0');
export function promotionDiscount(product: PromotionProduct, price: string): string {
  const base = scaled(product.price, 4), cents = scaled(price, 2);
  return discountFromSource(product, base, cents * 100n);
}
function discountFromSource(product: PromotionProduct, base: bigint, amount: bigint): string {
  if (base <= 0n || amount <= 0n || amount > base) throw Error('活动价须大于 0 且不高于当前售价');
  if (product.min_price && amount < scaled(product.min_price, 4)) throw Error('活动价不能低于商品最低价');
  return text2(((base - amount) * 10000n + base / 2n) / base);
}
export function initialPromotionSetting(product: PromotionProduct): PromotionSetting {
  const source = product.promo_price && Number(product.promo_price) > 0 ? product.promo_price : product.price;
  // Source prices have four decimals. Default to whole cents, rounding down so
  // the initialized action price never exceeds the synchronized source price.
  let price = String(source ?? ''), discount = '';
  try {
    const cents = text2(scaled(source, 4) / 100n);
    discount = promotionDiscount(product, cents);
    price = cents;
  } catch { /* Show invalid source values for explicit correction at submission. */ }
  return { action_price: price, discount, stock: 0 };
}
export function promotionSubmission(products: PromotionProduct[], settings: Record<string, PromotionSetting>) {
  return products.map(product => {
    const label = '货号 ' + (product.offer_id || product.id);
    const setting = settings[String(product.id)];
    if (!setting) throw Error(label + '：请重新加载已选商品');
    try { promotionDiscount(product, setting.action_price); }
    catch (error) { throw Error(label + ' 的活动价：' + (error as Error).message); }
    const stock = Number(setting.stock);
    if (setting.stock === null || String(setting.stock).trim() === '' || !Number.isSafeInteger(stock) || stock < 0 || stock > 999999) throw Error(label + ' 的活动库存须为 0～999999 的整数');
    return { id: product.id, action_price: text2(scaled(setting.action_price, 2)), stock };
  });
}
export function promotionPrice(product: PromotionProduct, discount: string): string {
  const off = scaled(discount, 2), base = scaled(product.price, 4);
  if (off >= 10000n) throw Error('折扣须为 0～99.99%，例如 10 表示降价 10%');
  const price = text2((base * (10000n - off) + 500000n) / 1000000n);
  promotionDiscount(product, price);
  return price;
}
export function batchPromotion(products: PromotionProduct[], mode: 'fixed' | 'multiply', input: string): Record<string, string> {
  if (!products.length) throw Error('请先选择商品');
  const factor = scaled(input, 2), output: Record<string, string> = {};
  if (mode === 'multiply' && factor <= 0n) throw Error('折扣倍数须大于 0');
  for (const product of products) {
    const current = mode === 'multiply' && product.promo_price && Number(product.promo_price) > 0 ? discountFromSource(product, scaled(product.price, 4), scaled(product.promo_price, 4)) : '0';
    const discount = mode === 'fixed' ? input : text2((scaled(current, 2) * factor + 50n) / 100n);
    output[String(product.id)] = promotionPrice(product, discount);
  }
  return output;
}
