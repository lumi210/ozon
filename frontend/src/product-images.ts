export type ProductImage = {id:string;url:string};
export function imageURLs(value:string):string[]{return [...new Set(String(value||'').split(/\r?\n/).map(s=>s.trim()).filter(Boolean))];}
export function validImageURL(value:string){try{const u=new URL(value);return ['http:','https:'].includes(u.protocol)&&!u.username&&!u.password;}catch{return false;}}
export function validateImages(images:ProductImage[]){if(images.length>15)throw Error('每个变体最多15张图片');if(images.some(i=>!validImageURL(i.url)))throw Error('请填写有效的公开图片链接');return images.map(i=>i.url).join('\n');}
export function moveImage(images:ProductImage[],id:string,target:string){const from=images.findIndex(i=>i.id===id),to=images.findIndex(i=>i.id===target);if(from<0||to<0||from===to)return images;const next=[...images],row=next.splice(from,1)[0]!;next.splice(to,0,row);return next;}
export function replaceSelectedImages(images:ProductImage[],ids:string[],urls:string[]){if(ids.length!==urls.length||urls.some(u=>!validImageURL(u)))throw Error('图片处理结果不完整，请重试');const replacements=new Map(ids.map((id,i)=>[id,urls[i]!]));return images.map(row=>({...row,url:replacements.get(row.id)||row.url}));}
export type ImageReplacement={id:string;source:string;url:string};
export function applyImageReplacements(images:ProductImage[],results:ImageReplacement[]){
 if(!results.length)throw Error('请选择可用的处理结果');
 const seen=new Set<string>();
 for(const r of results){if(seen.has(r.id)||!validImageURL(r.url))throw Error('图片处理结果无效');seen.add(r.id);if(!images.some(i=>i.id===r.id&&i.url===r.source))throw Error('原图片已变化，请重新选择图片处理');}
 return replaceSelectedImages(images,results.map(r=>r.id),results.map(r=>r.url));
}
export function imageBatchPlan(images:ProductImage[],ids:string[],operation:string,cap:Record<string,any>){
 const rows=images.filter(i=>ids.includes(i.id));if(!rows.length||rows.length>15)throw Error('请选择1至15张图片');
 if(!['image_translate','image_redraw'].includes(operation))throw Error('图片处理类型无效');
 if(!(cap.operations?.[operation]??cap.configured))throw Error('请先在平台后台配置对应图片服务');
 const unit=cap.fees?.[operation];if(!Number.isSafeInteger(unit)||unit<0||unit>1000000)throw Error('后台尚未设置有效的图片处理费率');
 const total=unit*rows.length;if(!Number.isFinite(Number(cap.balance)))throw Error('无法读取毛豆余额，请刷新后重试');if(Number(cap.balance)<total)throw Error('毛豆余额不足');return{rows,unit,total};
}
export function imageTaskItem(image:ProductImage,operation:'image_translate'|'image_redraw',language:'ru'|'en',prompt:string,portraitRussian=false){
 if(portraitRussian&&operation!=='image_redraw')throw Error('俄语3:4主图须使用重绘模型');
 if(portraitRussian)return{key:image.id,image:image.url,purpose:'main_3_4',to:'ru'};
 return{key:image.id,image:image.url,to:language,prompt};
}
export const imageCompletionTarget=8;
export const imageCompletionThemes=['卖点主视觉','使用场景','细节展示','配件与构成','设计亮点','场景延展','收尾主视觉'];
export function imageCompletionPlan(images:ProductImage[],cap:Record<string,any>){
 if(!images.length)throw Error('请先添加至少1张商品参考图');
 if(images.length>=imageCompletionTarget)throw Error('已有8张或更多图片，无需补图');
 validateImages(images);
 if(new Set(images.map(i=>i.url)).size!==images.length)throw Error('参考图片不能重复');
 const readiness=imageBatchPlan(images,[images[0]!.id],'image_redraw',cap);
 const count=imageCompletionTarget-images.length,total=count*readiness.unit;
 if(Number(cap.balance)<total)throw Error('毛豆余额不足');
 return{count,unit:readiness.unit,total};
}
export function appendImageCompletion(images:ProductImage[],references:ProductImage[],generated:ProductImage[]){
 if(!generated.length)throw Error('请选择要添加的生成图片');
 if(references.some(ref=>!images.some(i=>i.id===ref.id&&i.url===ref.url)))throw Error('参考图片已变化，请重新生成补图');
 if(images.length+generated.length>imageCompletionTarget)throw Error('当前图片已变化，添加后将超过8张，请减少选择');
 const urls=new Set(images.map(i=>i.url)),ids=new Set(images.map(i=>i.id));
 for(const image of generated){if(!validImageURL(image.url)||urls.has(image.url)||ids.has(image.id))throw Error('生成图片无效或已经添加');urls.add(image.url);ids.add(image.id);}
 return[...images,...generated];
}
export type ImageCompletionResult={id:string;key:string;url:string;status:string;error:string;fee:number};
export function imageCompletionRetryPlan(images:ProductImage[],references:ProductImage[],results:ImageCompletionResult[],applied:string[]){
 const failed=results.filter(r=>r.status==='failed');
 if(!failed.length)throw Error('没有可重试的失败补图');
 if(references.some(ref=>!images.some(i=>i.id===ref.id&&i.url===ref.url)))throw Error('参考图片已变化，请结束本次补图后重新生成');
 const remaining=results.filter(r=>r.status==='success'&&validImageURL(r.url)&&!applied.includes(r.key)&&!images.some(i=>i.url===r.url));
 if(images.length+remaining.length+failed.length>imageCompletionTarget)throw Error('当前图片已变化，重试后将超过8张，请结束本次补图后重新生成');
 if(failed.some(r=>!(/^[1-9][0-9]*$/).test(r.id)||!Number.isSafeInteger(r.fee)||r.fee<0||r.fee>1000000)||new Set(failed.map(r=>r.id)).size!==failed.length)throw Error('无法核对失败项和重试费用，请到任务中心查看');
 return{ids:failed.map(r=>r.id),count:failed.length,total:failed.reduce((total,r)=>total+r.fee,0)};
}
