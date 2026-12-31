// Shared by the worker and extension pages; every collection path uses this engine.
export const RANGE_FIELDS = [
 ['rating','评分','',5],['monthly_sales','月销量','件'],['monthly_revenue','月销售额','金额'],
 ['price','价格','金额'],['weight_g','重量','g'],['listing_days','上架时间','天'],
 ['turnover_pct','月周转动态','%'],['ad_cost_pct','广告费占比','%',100],
 ['promotion_days','参与促销天数','天'],['promotion_discount_pct','参与促销的折扣','%',100],
 ['promotion_conversion_pct','促销活动的转化率','%',100],['paid_promotion_days','付费推广天数','天'],
 ['card_views','商品卡浏览量','次'],['card_cart_pct','商品卡加购率','%',100],
 ['search_views','搜索目录浏览量','次'],['search_cart_pct','搜索目录加购率','%',100],
 ['exposure_conversion_pct','展示转化率','%',100],['return_cancel_pct','退货取消率','%',100],
 ['follower_count','跟卖人数','人'],['follower_min_price','跟卖最低价','金额'],
];
export const FULFILLMENTS=[['any','不限'],['FBO','FBO（平台仓）'],['FBS','FBS（卖家仓）'],['rFBS','rFBS（卖家自配送）']];
const countKeys=new Set(['monthly_sales','listing_days','promotion_days','paid_promotion_days','card_views','search_views','follower_count']);
const number=value=>value!==null&&value!==undefined&&String(value).trim()!==''&&Number.isFinite(Number(value))?Number(value):null;
export function normalizeRule(input){
 const name=String(input.name||'').trim(),tag=String(input.tag||'').trim();
 if(!name||[...name].length>15||!tag||[...tag].length>6)throw Error('规则名称须为 1～15 字，标签名称须为 1～6 字');
 const priority=number(input.priority??0);if(priority===null||!Number.isInteger(priority)||Math.abs(priority)>999999)throw Error('优先级须为 -999999～999999 的整数');
 const color=String(input.color||'');if(color&&!/^#[0-9a-f]{6}$/i.test(color))throw Error('卡片背景颜色无效');
 const brand=input.brand||'any',fulfillment=input.fulfillment||'any',currency=input.currency||'CNY',followerScope=input.followerScope||'total';
 if(!['total','returned'].includes(followerScope))throw Error('跟卖人数统计口径无效');
 if(!['any','branded','unbranded'].includes(brand)||!FULFILLMENTS.some(([v])=>v===fulfillment)||!['CNY','RUB','USD','EUR','KZT','BYN'].includes(currency))throw Error('品牌、发货模式或金额币种无效');
 const ranges={};for(const [key,label,,max] of RANGE_FIELDS){
  const raw=input.ranges?.[key]||{},min=number(raw.min),upper=number(raw.max);
  if(raw.min!=null&&String(raw.min).trim()!==''&&min===null||raw.max!=null&&String(raw.max).trim()!==''&&upper===null)throw Error(label+'请输入有效数字');
  for(const n of [min,upper])if(n!==null&&(n<(key==='turnover_pct'?-100:0)||n>(max??99999999999999)||countKeys.has(key)&&!Number.isInteger(n)))throw Error(label+'范围无效'+(max?'（最大 '+max+'）':''));
  if(min!==null&&upper!==null&&min>upper)throw Error(label+'最小值不能大于最大值');
  if(min!==null||upper!==null)ranges[key]={min,max:upper};
 }
 return {id:String(input.id||crypto.randomUUID()).slice(0,80),name,tag,priority,color,autoFavorite:input.autoFavorite===true,enabled:input.enabled!==false,brand,fulfillment,currency,followerScope,ranges};
}
export function normalizeRules(rules){if(!Array.isArray(rules)||rules.length>100)throw Error('最多保存 100 条采集规则');const list=rules.map(normalizeRule);if(new Set(list.map(r=>r.id)).size!==list.length)throw Error('规则编号重复');return list;}
export function matchRule(rule,item){
 const metrics=item.detail?.metrics||{},missing=[],failed=[];
 const check=(label,value,expected)=>{if(value==null||value==='')missing.push(label);else if(value!==expected)failed.push(label+'不符合');};
 if(rule.brand!=='any')check('品牌',metrics.brand,rule.brand);
 if(rule.fulfillment!=='any')check('发货模式',metrics.fulfillment,rule.fulfillment);
 for(const [key,label,,max] of RANGE_FIELDS){
  const range=rule.ranges[key];if(!range)continue;
  let v=number(key==='price'?item.price:key==='follower_count'&&rule.followerScope==='returned'?metrics.visible_seller_count:metrics[key]);
  if(v!==null&&(v<(key==='turnover_pct'?-100:0)||v>(max??99999999999999)||countKeys.has(key)&&!Number.isInteger(v)))v=null;
  if(key==='price'&&(item.errors||item.detail?.errors||[]).some(e=>e.field==='price'))v=null;
  if(v===null){missing.push(key==='follower_count'&&rule.followerScope!=='returned'&&metrics.visible_seller_count!=null?'跟卖总数未确认（已返回 '+metrics.visible_seller_count+' 人）':key==='turnover_pct'&&metrics.turnover_status==='not_provided'?'月周转动态（平台本周期未提供）':label);continue;}
  if(['price','monthly_revenue','follower_min_price'].includes(key)){
   const currency=key==='price'?item.detail?.currency:(metrics[key+'_currency']||item.detail?.currency);
   if(!currency){missing.push(label+'币种');continue;}
   if(currency!==rule.currency){failed.push(label+'币种须为 '+rule.currency);continue;}
  }
  if(range.min!==null&&v<range.min||range.max!==null&&v>range.max)failed.push(label+'不在范围内');
 }
 return {matched:!missing.length&&!failed.length,missing,failed};
}
export function evaluateRules(rules,item){
 const active=rules.filter(r=>r.enabled).map((r,i)=>({r,i})).sort((a,b)=>b.r.priority-a.r.priority||a.i-b.i).map(x=>x.r);
 if(!active.length)return {allowed:true,rule:null,reason:'未启用规则，不筛选',checks:[]};
 const checks=active.map(rule=>({id:rule.id,name:rule.name,...matchRule(rule,item)}));
 const index=checks.findIndex(c=>c.matched);
 if(index>=0)return {allowed:true,rule:active[index],reason:'匹配：'+active[index].name+(active[index].followerScope==='returned'&&active[index].ranges.follower_count?'（跟卖人数按已返回范围）':''),checks};
 return {allowed:false,rule:null,reason:checks.map(c=>c.name+'：'+[...c.failed,...(c.missing.length?['缺少 '+c.missing.join('、')]:[])].join('；')).join(' / '),checks};
}
export function applyRules(rules,item){
 const result=evaluateRules(rules,item);if(!result.allowed)throw Error('不符合采集规则：'+result.reason);
 const payload=structuredClone(item);delete payload.collected_id;
 if(payload.detail)delete payload.detail.collection_rule;
 if(result.rule)payload.detail ||= {};
 if(result.rule){const r=result.rule;payload.detail.collection_rule={id:r.id,name:r.name,tag:r.tag,color:r.color,priority:r.priority,auto_favorite:r.autoFavorite,criteria:{brand:r.brand,fulfillment:r.fulfillment,currency:r.currency,follower_scope:r.followerScope||'total',ranges:r.ranges},matched_at:new Date().toISOString()};}
 return {payload,result};
}
