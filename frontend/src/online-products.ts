import type {RecordData as Row} from './api';
export function pricePreview(row:Row,mode:string,value:number,oldRate?:number){
 const price=mode==='rate'?Number(row.price)*value:mode==='diff'?Number(row.price)+value:value;
 const rounded=Math.round(price*10000)/10000;
 const old=oldRate==null?Number(row.old_price):Math.round(rounded*oldRate*10000)/10000;
 if(!Number.isFinite(rounded)||rounded<=0)throw Error('售价必须大于零');
 if(old>0&&old<=rounded)throw Error('划线价必须高于售价，请调整售价或设置划线价倍数');
 return {price:rounded,old_price:old};
}
export function stockShop(rows:Row[]){const shops=[...new Set(rows.map(r=>String(r.shop_id)))];if(shops.length!==1)throw Error('批量库存操作须选择同一店铺的商品');return shops[0]!;}
export function stockValue(mode:string,value:number){if(!Number.isSafeInteger(value)||Math.abs(value)>999999||(mode==='fixed'&&value<0))throw Error('库存须为整数，范围不超过999999');return value;}
