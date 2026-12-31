export type SelectionScope={id:string;name:string;parent_id?:string;path?:string[]};
export type SelectionRange='expanded'|'selected'|'quick';
export type SelectionSyncMode='continue'|'merge'|'replace';
export type SelectionHistory={company?:string;count:number;scope_progress:Record<string,{next_offset:number;finished:boolean;limited:boolean}>;active_scope?:string;next_offset?:number;import_mode?:'merge'|'replace';batch_ended?:boolean};
export function selectionSyncScopes(categories:SelectionScope[],range:SelectionRange,selected:string[]=[]):SelectionScope[]{
 if(range==='quick')return [{id:'',name:'全类目热门商品'}];
 if(range==='expanded')return categories.filter(c=>!c.parent_id);
 const byId=new Map(categories.map(c=>[c.id,c]));
 const chosen=new Set(selected.filter(id=>byId.has(id)));
 return [...chosen].filter(id=>{
  const visited=new Set([id]);let parent=byId.get(id)?.parent_id;
  while(parent&&!visited.has(parent)){
   if(chosen.has(parent))return false;
   visited.add(parent);parent=byId.get(parent)?.parent_id;
  }
  return true;
 }).map(id=>byId.get(id)!);
}
export async function syncSelection(options:{scopes:SelectionScope[];categories?:SelectionScope[];expandCapped?:boolean;mode:SelectionSyncMode;history?:SelectionHistory;read:(scope:string,offset:number)=>Promise<any>;save:(data:any)=>Promise<any>;stopped:()=>boolean;progress:(text:string)=>void;pause:()=>Promise<void>}){
 let batches=0,count=options.mode==='replace'?0:options.history?.count||0,capped=0,expanded=0,pages=0,omittedRates=0,added=0,updated=0,skipped=0;const warnings=new Set<string>();
 const queue=[...new Map(options.scopes.map(scope=>[scope.id,scope])).values()];
 const scheduled=new Set(queue.map(scope=>scope.id));
 const children=new Map<string,SelectionScope[]>();
 for(const category of options.categories||[]){
  if(!category.parent_id)continue;
  const siblings=children.get(category.parent_id)||[];
  siblings.push(category);children.set(category.parent_id,siblings);
 }
 const result=(stopped:boolean)=>({count,capped,expanded,pages,added,updated,skipped,stopped,warnings:[...warnings,...(omittedRates?[`平台返回 ${omittedRates} 个超出0–100%的比例值，已按缺失保存；商品及链接已保留`]:[])]});
 if(count>=20000){warnings.add('已达到20000件快照上限');return result(true);}
 for(let index=0;index<queue.length;index++){
  if(options.stopped())return result(true);
  const scope=queue[index];
  const previous=options.mode==='continue'?options.history?.scope_progress?.[scope.id]:undefined;
  const resume=previous&&!previous.finished&&options.history?.active_scope===scope.id&&!options.history.batch_ended&&previous.next_offset>0&&previous.next_offset<2000&&previous.next_offset%50===0&&['replace','merge'].includes(options.history.import_mode||'');
  const mode=resume?options.history!.import_mode!:(batches===0&&options.mode==='replace'?'replace':'merge');let savedBatch=false,limited=previous?.limited||false;
  if(previous?.finished)skipped++;
  for(let offset=previous?.finished?2000:resume?previous!.next_offset:0;offset<2000;offset+=50){
   if(options.stopped())return result(true);
   options.progress(scope.name+' · 第 '+(offset/50+1)+' 页，累计 '+count+' 件');
   const data=await options.read(scope.id,offset);
   if(data.category_warning)warnings.add(data.category_warning);
   if(!Array.isArray(data.items))throw Error('商品响应格式变化，已保留保存的数据');
   limited ||= data.source_limited===true||(Number.isSafeInteger(data.source_total)&&data.source_total>=1000);
   if(!data.items.length&&offset===0)break;
   if(!data.items.length)data.has_more=false;
   limited ||= offset+data.items.length>=1000;
   const saved=await options.save({...data,mode});
   const pageAdded=Number.isSafeInteger(saved.added_count)?saved.added_count:Math.max(0,saved.count-count);
   added+=pageAdded;updated+=Number.isSafeInteger(saved.updated_count)?saved.updated_count:Math.max(0,data.items.length-pageAdded);
   count=saved.count;pages++;savedBatch=true;
   if(Number.isSafeInteger(saved.omitted_rate_count)&&saved.omitted_rate_count>0)omittedRates+=saved.omitted_rate_count;
   options.progress(scope.name+' · 本次新增 '+added+' 件，累计 '+count+' 件（SKU去重）'+(omittedRates?'；'+omittedRates+' 个比例值按缺失保存':''));
   if(count>=20000){warnings.add('已达到20000件快照上限');return result(true);}
   if(!data.has_more)break;
   await options.pause();
  }
  if(savedBatch)batches++;
  if(options.stopped())return result(true);
  if(limited){
   const next=options.expandCapped!==false&&scope.id?(children.get(scope.id)||[]).filter(child=>!scheduled.has(child.id)):[];
   if(next.length){
    for(const child of next)scheduled.add(child.id);
    queue.splice(index+1,0,...next);expanded++;
    options.progress(scope.name+' · 已达到平台返回上限，自动继续采集 '+next.length+' 个下级类目；累计 '+count+' 件');
   }else capped++;
  }
  if(savedBatch&&!options.stopped())await options.pause();
 }
 if(skipped&&!pages)warnings.add('所选范围已读取完毕，暂无未读范围。可选择其他类目继续采集，或选择“刷新已采集范围”检查平台新增商品。');
 return result(options.stopped());
}
export function selectionCategoryOptions(paths:Record<string,string>[],filters:Record<string,string>,level:2|3){
 const key='category'+level;return [...new Set(paths.filter(p=>(!filters.category1||p.category1===filters.category1)&&(level!==3||!filters.category2||p.category2===filters.category2)).map(p=>p[key]).filter(Boolean))].sort().map(value=>({value,label:value}));
}
