export type BatchRow = { id: string | number; item_id: string | number; price: string | number; detail?: { currency?: string } };
export type PriceMode = 'multiply' | 'fixed';

function scaled(value: unknown, digits: number, label: string): bigint {
  const text = String(value ?? '').trim();
  if (!new RegExp('^\\d+(?:\\.\\d{1,' + digits + '})?$').test(text)) throw Error(label + '须为有效正数，最多 ' + digits + ' 位小数');
  const [whole, fraction = ''] = text.split('.');
  const amount = BigInt(whole!) * 10n ** BigInt(digits) + BigInt(fraction.padEnd(digits, '0'));
  if (amount <= 0n || amount > 1000000000000n * 10n ** BigInt(digits)) throw Error(label + '须大于 0 且不超过 1 万亿');
  return amount;
}
function moneyText(cents: bigint): string {
  if (cents <= 0n || cents > 100000000000000n) throw Error('计算结果须大于 0 且不超过 1 万亿');
  return (cents / 100n) + '.' + (cents % 100n).toString().padStart(2, '0');
}

// Calculate the complete batch before mutating any row. Currency conversion is
// deliberately explicit: multiplying CNY is not a conversion into RUB.
export function batchPrices(rows: BatchRow[], currency: string, mode: PriceMode, input: string, field: 'price' | 'old', other: Record<string, string>): Record<string, string> {
  if (!rows.length) throw Error('没有可设置的商品');
  if (!currency) throw Error('请先选择同币种店铺');
  const factor = scaled(input, mode === 'multiply' ? 4 : 2, mode === 'multiply' ? '倍数' : '固定价格');
  const output: Record<string, string> = {};
  for (const row of rows) {
    let cents = factor;
    if (mode === 'multiply') {
      if (row.detail?.currency?.toUpperCase() !== currency.toUpperCase()) throw Error('SKU ' + row.item_id + ' 的来源币种与店铺不同或未知，请填写目标币种固定值或逐件定价');
      // Sources may carry four decimals; round only once at the final cent.
      cents = (scaled(row.price, 4, 'SKU ' + row.item_id + ' 来源价格') * factor + 500000n) / 1000000n;
    }
    const value = moneyText(cents), key = String(row.id);
    if (other[key]?.trim()) {
      const existing = scaled(other[key], 2, field === 'old' ? '售价' : '划线价');
      if (field === 'old' ? cents <= existing : cents >= existing) throw Error('SKU ' + row.item_id + ' 的划线价必须高于售价，请先调整价格');
    }
    output[key] = value;
  }
  return output;
}

export function offerPrefix(value: string): string {
  const prefix = value.trim().toUpperCase();
  if (!/^[A-Z]{1,10}$/.test(prefix)) throw Error('货号前缀请填写 1～10 位英文字母');
  return prefix;
}
export function batchOffers(rows: BatchRow[], prefix: string, suffix: string): Record<string, string> {
  const start = offerPrefix(prefix), output: Record<string, string> = {}, seen = new Set<string>();
  for (const row of rows) {
    const value = start + '-' + row.item_id + '-' + suffix;
    if (!/^[A-Z0-9-]+$/i.test(value) || value.length > 50 || seen.has(value)) throw Error('SKU ' + row.item_id + ' 无法生成唯一且不超过 50 字符的货号，请手动填写');
    output[String(row.id)] = value; seen.add(value);
  }
  return output;
}
