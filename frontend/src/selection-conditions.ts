export type ConditionProduct=Record<string,any>&{sku:string;title:string;image?:string};
export const conditionPresets=[
 {key:'light',name:'跨境轻小件新品',values:{brand_mode:'unbranded',listing_days_max:'90',weight_g_max:'2000',sales_min:'5',sales_max:'200'}},
 {key:'conversion',name:'高加购低未赎回',values:{card_cart_rate_min:'10',return_cancel_rate_max:'15'}},
 {key:'new',name:'近30天新品',values:{listing_days_max:'30'}},
 {key:'all',name:'全部已同步商品',values:{}},
];
export function conditionQuery(filters:Record<string,string>,modes:string[],copyable:boolean){
 const query:Record<string,string>={};
 for(const [key,raw] of Object.entries(filters)){
  const value=String(raw??'').trim();if(!value)continue;
  if(/_(min|max)$/.test(key)){
   if(!/^-?\d+(?:\.\d+)?$/.test(value)||!Number.isFinite(Number(value)))throw Error('请填写有效的筛选数值');
   const number=Number(value);if(number<0&&!key.startsWith('growth_'))throw Error('该筛选条件不能为负数');
   if(key.startsWith('rating_')&&number>5)throw Error('评分范围为0至5');
   if(key.includes('_rate_')&&number>100)throw Error('比例范围为0至100%');
  }
  query[key]=value;
 }
 for(const key of Object.keys(query).filter(k=>k.endsWith('_min'))){const max=key.replace(/_min$/,'_max');if(max in query&&Number(query[key])>Number(query[max]))throw Error('最小值不能大于最大值');}
 if(modes.length)query.fulfillments=modes.join(',');if(copyable)query.copyable='true';return query;
}
export function metric(value:unknown,suffix=''){
 if(value==null||value===''||!Number.isFinite(Number(value)))return '—';
 return Number(value).toLocaleString('zh-CN',{maximumFractionDigits:2})+suffix;
}
export function ozonProductLink(row:ConditionProduct){
 if(!/^\d{5,20}$/.test(row.sku))return '';
 try{const url=new URL(row.url);const slug=url.pathname.replace(/\/$/,'').replace(/^\/product\//,'');if(url.protocol==='https:'&&!url.username&&!url.password&&!url.port&&['ozon.ru','www.ozon.ru','ozon.kz','www.ozon.kz','ozon.by','www.ozon.by'].includes(url.hostname)&&url.pathname.startsWith('/product/')&&!slug.includes('/')&&(slug===row.sku||slug.endsWith('-'+row.sku)))return url.href;}catch{}
 return 'https://www.ozon.ru/product/'+row.sku+'/';
}
