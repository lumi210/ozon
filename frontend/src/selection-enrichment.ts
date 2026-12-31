export async function enrichSelection(options:{items:{sku:string}[];read:(sku:string)=>Promise<any>;save:(data:any)=>Promise<any>;apply:(sku:string,data:any)=>void;stopped:()=>boolean;progress:(text:string)=>void;pause:()=>Promise<void>}){
 let attempted=0,weighted=0,missing=0,failed=0,blocked=false;const errors:string[]=[];
 for(const item of options.items){
  if(options.stopped())break;
  attempted++;options.progress('正在读取 '+item.sku+'，第 '+attempted+'/'+options.items.length+' 件');
  try{
   const data=await options.read(item.sku);
   if(String(data.sku)!==item.sku)throw Error('返回SKU不匹配，未保存');
   const updated=await options.save(data);options.apply(item.sku,updated);
   if(updated.weight_g!=null&&Number(updated.weight_g)>0)weighted++;else missing++;
   if(data.warning){
    errors.push('SKU '+item.sku+'：'+data.warning);
    if(/403|429|登录|验证|账号.*切换|快照已变化|连接|插件|通信|超时|Failed to fetch|网络/.test(data.warning)){blocked=true;break;}
   }
  }catch(e:any){
   failed++;const reason=e?.message||'读取失败';errors.push('SKU '+item.sku+'：'+reason);
   if(/403|429|登录|验证|账号.*切换|快照已变化|连接|插件|通信|超时|Failed to fetch|网络/.test(reason)){blocked=true;break;}
  }
  if(attempted<options.items.length&&!options.stopped())await options.pause();
 }
 return {attempted,weighted,missing,failed,blocked,stopped:options.stopped(),errors};
}
