export type ListingAIMode='category'|'title'|'tags'|'description';
type Row=Record<string,any>;
export const listingAILabels:Record<ListingAIMode,string>={category:'AI 匹配类目',title:'AI 生成俄语标题',tags:'AI 生成俄语标签',description:'AI 生成俄语简介'};
export function isHashtagAttribute(def:Row){return !def.dictionary_id&&/(主题标签|话题标签|hashtags?|х[еэ]штег)/i.test(String(def.name));}
export function listingAISource(form:Row,variants:Row[],attributes:Row[],collected:Row){
 const cut=(v:any,n:number)=>String(v||'').slice(0,n);
 const source={title:cut(form.name||collected.title,500),original_title:cut(collected.title,500),description:cut(form.description||collected.description,6000),attributes:collected.attributes||{},current_attributes:attributes.slice(0,80),variants:variants.slice(0,100).map(v=>({name:cut(v.name,200)}))};
 if(!source.title.trim())throw Error('请先填写商品标题或读取采集商品');
 if(new TextEncoder().encode(JSON.stringify(source)).length>28000)throw Error('商品来源资料超过28KB，请缩减描述或属性后重试');
 return source;
}
export function listingAITarget(mode:ListingAIMode,form:Row,variants:Row[],attributes:Row[],shop:string,def?:Row){
 return JSON.stringify([shop,...(mode==='category'?[form.category_id,form.type_id,attributes,variants.map(v=>[v.key,v.attributes])]:mode==='title'?[form.name,variants.map(v=>[v.key,v.name])]:mode==='description'?[form.description]:[form.category_id,form.type_id,def?.id,def?.complex_id,attributes.filter(a=>String(a.id)===String(def?.id)&&String(a.complex_id||0)===String(def?.complex_id||0))])]);
}
export function listingAITagValue(def:Row,out:Row){
 if(!isHashtagAttribute(def)||String(def.id)!==String(out.attribute_id)||String(def.complex_id||0)!==String(out.complex_id||0))throw Error('标签属性已变化，请重新生成');
 if(!Array.isArray(out.tags)||!out.tags.length||out.tags.some((v:any)=>typeof v!=='string'||!/^#[\p{L}\p{N}_]+$/u.test(v)||[...v].length>30))throw Error('AI返回的标签格式无效');
 return def.is_collection?out.tags:out.tags.join(' ');
}
