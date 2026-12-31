export type ShareTarget = {category_id:string|number;name:string;level:number};
export type ShareFailure = {category_id:string|number;name:string;reason:string};
export type ShareProgress = {total:number;processed:number;saved:number;failures:ShareFailure[];cancelled:boolean;fatal:string};
const fatalError=(text:string)=>/公司.*(切换|变化|退出)|周期.*(变化|更新)|账号已切换|请先连接|请重新连接|未检测到插件|尚未检测到插件/.test(text);
const transientError=(text:string)=>/超时|timeout|网络|fetch|通信|429|50[0234]|限流|频繁/i.test(text);
export async function supplementCategoryPage(targets:ShareTarget[], options:{
 read:(row:ShareTarget)=>Promise<any>;save:(data:any)=>Promise<unknown>;
 progress:(state:ShareProgress,row:ShareTarget,attempt:number)=>void;
 cancelled:()=>boolean;wait?:(ms:number)=>Promise<void>;
}):Promise<ShareProgress>{
 const state:ShareProgress={total:targets.length,processed:0,saved:0,failures:[],cancelled:false,fatal:''};
 const wait=options.wait||((ms:number)=>new Promise<void>(resolve=>setTimeout(resolve,ms)));
 for(const row of targets){
  if(options.cancelled()){state.cancelled=true;break;}
  if(state.processed)await wait(1000);
  if(options.cancelled()){state.cancelled=true;break;}
  let reason='';
  for(let attempt=1;attempt<=3;attempt++){
   options.progress(state,row,attempt);
   try{
    const data=await options.read(row);
    const item=data?.items?.[0];
    if(data?.items?.length!==1||String(item?.category_id)!==String(row.category_id))throw new Error('补充响应与当前类目不匹配');
    const errors=[item.source?.error,item.brand?.error].filter(Boolean).map(String);
    if(errors.some(fatalError))throw new Error(errors.join('；'));
    if(errors.some(transientError)&&attempt<3){await wait(attempt*2000);if(options.cancelled())break;continue;}
    await options.save(data);state.saved++;
    reason=errors.join('；');
    break;
   }catch(e:any){
    reason=String(e?.message||e);
    if(fatalError(reason)){state.fatal=reason;break;}
    if(attempt<3&&transientError(reason)){await wait(attempt*2000);if(options.cancelled())break;continue;}
    break;
   }
  }
  if(options.cancelled()){state.cancelled=true;break;}
  state.processed++;
  if(reason)state.failures.push({category_id:row.category_id,name:row.name,reason});
  options.progress(state,row,0);
  if(state.fatal)break;
 }
 return state;
}
