import test from 'node:test';
import assert from 'node:assert/strict';
import { promotionTitleText, promotionTypeText, productIssueText, productStatusText } from '../src/ozon-localization.ts';

test('screenshot promotion names and types have distinct Chinese translations', () => {
  for (const [original, chinese] of [
    ['Новогодний максимальный бустинг: усиление', '新年最大力度推广: 加强版'],
    ['Новогодний максимальный бустинг', '新年最大力度推广'],
    ['Новогодний супербустинг', '新年超级推广'],
    ['Эластичный бустинг. Без ограничения срока действия', '弹性推广 · 长期有效'],
  ]) {
    const result = promotionTitleText(original);
    assert.equal(result.text, chinese);
    assert.equal(result.original, original);
    assert.equal(result.translated, true);
  }
  assert.equal(promotionTypeText('STOCK_DISCOUNT').text, '库存折扣');
  assert.equal(promotionTypeText('ELASTIC_BOOSTING').text, '弹性推广');
});

test('promotion translation preserves dates and handles case and repeated calls', () => {
  const title = '  НОВОГОДНИЙ СУПЕРБУСТИНГ 2027 / Ozon  ';
  assert.equal(promotionTitleText(title).text, '新年超级推广 2027 / Ozon');
  assert.equal(promotionTitleText(title).text, '新年超级推广 2027 / Ozon');
  assert.equal(promotionTypeText(' stock_discount ').text, '库存折扣');
});

test('screenshot combined photo warnings translate without changing the stored source', () => {
  const ad = 'На дополнительном фото есть: надписи («кэшбэк», «розыгрыш»), номера телефонов, ссылки на сайты, аккаунты в социальных сетях, QR-коды, рекламные акции, цены, призывы к действию в сторонних интернет или офлайн магазинах - логотипы других магазинов, маркетплейсов, федеральных торговых сетей и т.п. Замените фото на изображение без рекламных надписей.';
  const download = 'Не удалось загрузить фото в карточку. Вы можете поставить товары без фото на склад, но покупатели не увидят товар на сайте. Проверьте, что ссылка на фото';
  const original = (ad + '；' + download).slice(0, 500);
  const result = productIssueText(original);
  assert.match(result.text, /附加图片含有广告信息/);
  assert.match(result.text, /商品图片加载失败/);
  assert.doesNotMatch(result.text, /\p{Script=Cyrillic}/u);
  assert.equal(result.original, original);
  assert.equal(result.translated, true);
  assert.match(productIssueText(ad.replace('дополнительном', 'главном')).text, /^主图/);
});

test('unknown and mixed messages stay explicitly untranslated with the full original', () => {
  for (const original of ['Неизвестная ошибка 123', 'NEW_ERROR: 123', '<script>alert(1)</script>']) {
    const result = productIssueText('image download failed；' + original);
    assert.equal(result.translated, false);
    assert.match(result.text, /图片下载失败/);
    assert.match(result.text, /暂未翻译/);
    assert.equal(result.original, 'image download failed；' + original);
  }
  for (const original of ['Совсем новая акция', 'Новогодний супербустинг с неизвестным условием', 'New event 2027']) {
    const result = promotionTitleText(original);
    assert.equal(result.translated, false);
    assert.equal(result.original, original);
    assert.match(result.text, /暂未翻译/);
  }
  assert.equal(promotionTypeText('NEW_TYPE').original, 'NEW_TYPE');
  assert.equal(promotionTypeText('NEW_TYPE').translated, false);
});

test('Chinese and empty values are retained and product statuses use Chinese', () => {
  for (const translate of [promotionTitleText, promotionTypeText, productStatusText, productIssueText]) {
    assert.deepEqual(translate('中文说明 Ozon 123'), { text: '中文说明 Ozon 123', translated: true });
    for (const blank of [null, undefined, '', '  ']) assert.equal(translate(blank).text, '—');
  }
  assert.equal(productStatusText('ready').text, '准备出售');
  assert.match(productStatusText('price_sent').text, /价格已提交/);
  assert.equal(productStatusText('UNKNOWN_STATUS').translated, false);
  assert.equal(productIssueText('failed_moderation').text, '审核未通过');
});
