export type OzonText = { text: string; original?: string; translated: boolean };

function source(value: unknown): string {
  return typeof value === 'string' ? value.trim() : '';
}
function localized(original: string, text: string, translated = true): OzonText {
  return { text, ...(original && original !== text ? { original } : {}), translated };
}
function isChinese(text: string): boolean {
  return /\p{Script=Han}/u.test(text) && !/\p{Script=Cyrillic}/u.test(text);
}

const promotionTypes: Record<string, string> = {
  STOCK_DISCOUNT: '库存折扣',
  ELASTIC_BOOSTING: '弹性推广',
  DISCOUNT: '折扣促销',
  VOUCHER_DISCOUNT: '优惠码折扣',
  DISCOUNT_WITH_CONDITION: '满额折扣',
  INSTALLMENT: '免息分期',
  INDIVIDUAL_DISCOUNT_BY_PRODUCTS: '卖家积分奖励',
  OZON_ACCOUNT_DISCOUNT: 'Ozon 银行卡优惠',
  MULTI_LEVEL_DISCOUNT_ON_AMOUNT: '阶梯满额折扣',
};

export function promotionTypeText(value: unknown): OzonText {
  const raw = source(value);
  if (!raw) return localized('', '—');
  const text = promotionTypes[raw.toUpperCase()];
  return text ? localized(raw, text) : isChinese(raw) ? localized(raw, raw)
    : localized(raw, '其他活动类型（暂未翻译）', false);
}

// Translate complete known phrases only. Never label an unknown campaign with
// another campaign's name; identifiers and the original platform title stay intact.
const promotionPhrases: [RegExp, string][] = [
  [/новогодний максимальный бустинг/giu, '新年最大力度推广'],
  [/новогодний супербустинг/giu, '新年超级推广'],
  [/эластичный бустинг/giu, '弹性推广'],
  [/без ограничения срока действия/giu, '长期有效'],
  [/усиление/giu, '加强版'],
  [/ч[её]рная пятница/giu, '黑色星期五'],
  [/киберпонедельник/giu, '网络星期一'],
  [/распродажа/giu, '大促'],
];
export function promotionTitleText(value: unknown): OzonText {
  const raw = source(value);
  if (!raw) return localized('', '—');
  if (isChinese(raw)) return localized(raw, raw);
  let text = raw.normalize('NFC').replace(/\s+/g, ' ');
  for (const [pattern, replacement] of promotionPhrases) text = text.replace(pattern, replacement);
  // Ozon, dates and numbers may legitimately remain in a translated title.
  const remainder = text.replace(/Ozon/gi, '').replace(/[\p{Script=Han}\p{Number}\p{Punctuation}\p{Separator}]/gu, '');
  return !remainder && text !== raw ? localized(raw, text.replace(/\. +/g, ' · '))
    : localized(raw, '促销活动（名称暂未翻译）', false);
}

const productStatuses: Record<string, string> = {
  created: '已创建', ready: '准备出售', imported: '已导入',
  price_sent: '价格已提交，待平台更新销售状态', processing: '处理中', pending: '待处理',
  moderating: '审核中', moderated: '审核完成', selling: '销售中',
  error: '商品存在错误', failed: '处理失败', failed_moderation: '审核未通过', import_failed: '导入失败',
  not_selling: '未在售', hidden: '已隐藏', offline: '已下架', out_of_stock: '缺货', archived: '已归档',
};
export function productStatusText(value: unknown): OzonText {
  const raw = source(value);
  if (!raw) return localized('', '—');
  const text = productStatuses[raw.toLowerCase()];
  return text ? localized(raw, text) : isChinese(raw) ? localized(raw, raw)
    : localized(raw, '其他平台状态（暂未翻译）', false);
}

function productIssuePart(raw: string): OzonText {
  if (isChinese(raw)) return localized(raw, raw);
  // These are platform templates, including messages cut short by the existing
  // 500-character storage limit. Keep the entire stored source available below.
  if (/^На (?:дополнительном|главном|основном) фото есть:/iu.test(raw) && /рекламных надписей/iu.test(raw)) {
    const photo = /^На дополнительном/iu.test(raw) ? '附加图片' : '主图';
    return localized(raw, photo + '含有广告信息，例如返现或抽奖文字、电话号码、网站或社交账号链接、二维码、促销价格、引导至其他线上或线下商店的信息，以及其他商店、平台或连锁商家的标识。请更换为不含广告信息的图片。');
  }
  if (/^Не удалось загрузить фото в карточку[.!]?(?:\s|$)/iu.test(raw)) {
    return localized(raw, '商品图片加载失败。无图商品可以入库，但买家无法在网站上看到商品。请检查图片链接是否可访问。');
  }
  const messages: Record<string, string> = {
    'не удалось загрузить изображение': '图片加载失败，请检查图片链接。',
    'image download failed': '图片下载失败，请检查图片链接。',
    'нет фото': '缺少商品图片。',
    'нет главного фото': '缺少商品主图。',
    'товар не прошёл модерацию': '商品未通过审核。',
    'товар не прошел модерацию': '商品未通过审核。',
    'ошибка валидации': '商品资料校验失败。',
  };
  const text = messages[raw.toLowerCase().replace(/[.!]+$/, '')] || productStatuses[raw.toLowerCase()];
  return text ? localized(raw, text) : localized(raw, '平台返回了商品问题，暂未翻译，请查看原文。', false);
}
export function productIssueText(value: unknown): OzonText {
  const raw = source(value);
  if (!raw) return localized('', '—');
  const parts = raw.split(/[；;\n]+/).map(part => part.trim()).filter(Boolean).map(productIssuePart);
  return localized(raw, parts.map(part => part.text).join('；'), parts.every(part => part.translated));
}
