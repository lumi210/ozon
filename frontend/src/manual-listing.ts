import { listingItem, type Row } from './workflows.ts';

export function pddCollectionVariants(row:Row):Row[]{
 if(row.platform!=='pdd')return [];
 const detail=row.detail_json||{},gallery=Array.isArray(detail.images)?detail.images:[row.cover_image];
 const skus=Array.isArray(detail.skus)&&detail.skus.length?detail.skus:[{}];
 const images=(values:any[])=>[...new Set(values.filter(v=>typeof v==='string'&&/^https?:\/\/\S+$/.test(v)))].slice(0,15).join('\n');
 return skus.filter((s:any)=>s&&typeof s==='object').slice(0,100).map((s:Row,index:number)=>({
  name:String(s.name||''),offer_id:('OZ-'+String(row.item_id||row.id)+'-'+String(index+1)).slice(0,50),
  source_sku_id:String(s.id||''),images:images([s.image,...gallery]),
  purchase_price:detail.currency==='CNY'&&Number(s.price||row.price)>0?String(s.price||row.price):'',
  price:'',old_price:'',attributes:[]
 }));
}

export function categoryChoices(nodes: Row[], parentID = '', path: string[] = []): Row[] {
  return nodes.flatMap(node => {
    if (node.disabled) return [];
    const category = String(node.description_category_id || parentID);
    const names = [...path, node.category_name || node.type_name].filter(Boolean);
    const children = categoryChoices(node.children || [], category, names);
    return node.type_id && category ? [{ value: `${category}:${node.type_id}`, label: names.join(' / '), category_id: category, type_id: String(node.type_id) }, ...children] : children;
  });
}
export function buildManualItems(form: Row, variants: Row[], attributes: Row[], definitions: Row[]) {
  if (!definitions.length) throw new Error('请先选择产品类目并读取属性');
  if (!variants.length || variants.length > 100) throw new Error('请添加 1～100 个变体');
  const offers = new Set<string>();
  return variants.map((variant, index) => {
    try {
      const own = variant.attributes || [];
      const attrs = [...attributes.filter(a => !own.some((v: Row) => String(v.id) === String(a.id) && String(v.complex_id || 0) === String(a.complex_id || 0))), ...own];
      for (const def of definitions) if (def.is_required && !attrs.some(a => String(a.id) === String(def.id) && String(a.complex_id||0)===String(def.complex_id||0) && a.values?.length) && !(String(def.id) === '4191' && form.description?.trim())) throw new Error('请填写必填属性：' + def.name);
      const item = listingItem({ ...form, ...variant, name: variant.name?.trim() || form.name }, attrs.filter(a => !a.complex_id));
      if (new TextEncoder().encode(item.offer_id).length > 50 || offers.has(item.offer_id)) throw new Error('货号须为 1～50 字节且各变体不能重复');
      offers.add(item.offer_id);
      if (item.images.length > 15) throw new Error('每个变体最多 15 张图片');
      for (const attr of attrs.filter(a=>String(a.id)==='11254')) for (const value of attr.values||[]) { try { const parsed=JSON.parse(value.value); if(!parsed || typeof parsed!=='object')throw new Error(); } catch { throw new Error('富内容须为有效 JSON 对象'); } }
      if (variant.barcode?.trim()) item.barcode = variant.barcode.trim();
      const groups = new Map<string, Row[]>();
      for (const a of attrs.filter(a => Number(a.complex_id) > 0)) { const key = String(a.complex_id); groups.set(key, [...(groups.get(key) || []), a]); }
      const url = (value: string) => { if (!/^https?:\/\/\S+$/.test(value)) throw new Error('视频地址须为公开 HTTP(S) 地址'); return value; };
      if (variant.video?.trim()) groups.set('100001', [{ id: 21841, complex_id: 100001, values: [{ value: url(variant.video.trim()) }] }, { id: 21837, complex_id: 100001, values: [{ value: variant.video_name?.trim() || item.name }] }]);
      if (variant.video_cover?.trim()) groups.set('100002', [{ id: 21845, complex_id: 100002, values: [{ value: url(variant.video_cover.trim()) }] }]);
      item.complex_attributes = [...groups.values()].map(attributes => ({ attributes }));
      return item;
    } catch (e: any) { throw new Error(`变体 ${index + 1}：${e.message}`); }
  });
}

export function onlineEditorState(item:Row,product:Row){
 const convert=(value:any,unit:string,weight=false)=>{const factors:Row=weight?{g:1,kg:1000,lb:453.59237,oz:28.349523125}:{mm:1,cm:10,in:25.4};const factor=factors[(unit|| (weight?'g':'mm')).toLowerCase()];if(!factor)throw Error('平台返回未知重量或尺寸单位');return Math.round(Number(value||0)*factor)||undefined;};
 const attrs=[...(item.attributes||[]),...(item.complex_attributes||[]).flatMap((g:Row)=>g.attributes||[])];
 const images=[item.primary_image,...(item.images||[])].filter((v:any)=>typeof v==='string'&&v);
 return {form:{name:item.name,category_id:String(item.description_category_id||''),type_id:String(item.type_id||''),description:attrs.find((a:Row)=>String(a.id)==='4191')?.values?.[0]?.value||'',weight:convert(item.weight,item.weight_unit,true),depth:convert(item.depth,item.dimension_unit),width:convert(item.width,item.dimension_unit),height:convert(item.height,item.dimension_unit),source_url:product.source_url||'',source_note:product.source_remark||''},attributes:attrs,
 variants:[{key:crypto.randomUUID(),name:'',offer_id:item.offer_id,price:String(item.price||''),old_price:Number(item.old_price)>0?String(item.old_price):'',images:[...new Set(images)].join('\n'),barcode:item.barcode||'',video:'',video_cover:'',purchase_price:product.source_price||'0',attributes:[]}],extra:{images360:item.images360||[],color_image:item.color_image||'',pdf_list:item.pdf_list||[],barcodes:item.barcodes||[]}};
}
