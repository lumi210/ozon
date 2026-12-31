import './content/parser.js';
import './content/ozon-data.js';
import './content/selection-reader.js';
export const readSelectionDetails=(sku,fetcher=fetch)=>globalThis.OzonERPReadSelectionDetails(sku,fetcher);

// Reuse an existing Ozon tab for its website origin and session. Never open
// tabs or automate platform verification.
export function createSelectionDetailsReader(browser){
 return async sku=>{
  if(!/^\d{5,20}$/.test(String(sku)))throw Error('SKU格式无效');
  const tabs=(await browser.tabs.query({url:['https://www.ozon.ru/*']})).filter(tab=>tab.id!=null&&!tab.discarded&&new URL(tab.url).origin==='https://www.ozon.ru');
  const tab=tabs.find(tab=>new URL(tab.url).pathname.match(/\/product\/(?:[^/]*-)?(\d+)\/?$/)?.[1]===String(sku))||tabs.find(tab=>tab.active)||tabs[0];
  if(!tab){
   try{return await readSelectionDetails(sku);}catch(error){throw Error(error.message+'；请先在同一浏览器打开Ozon商品页，完成登录或平台验证后重试');}
  }
  const current=await browser.tabs.get(tab.id);
  if(new URL(current.url).origin!=='https://www.ozon.ru')throw Error('Ozon商品页面已切换，请重新打开后重试');
  await browser.scripting.executeScript({target:{tabId:tab.id,frameIds:[0]},world:'ISOLATED',files:['content/parser.js','content/ozon-data.js','content/selection-reader.js']});
  const results=await browser.scripting.executeScript({target:{tabId:tab.id,frameIds:[0]},world:'ISOLATED',args:[String(sku)],func:async requestedSKU=>{
   if(location.origin!=='https://www.ozon.ru')return {ok:false,error:'Ozon商品页面已切换'};
   try{return {ok:true,data:await globalThis.OzonERPReadSelectionDetails(requestedSKU,fetch,location.origin)};}catch(error){return {ok:false,error:error.message};}
  }});
  const result=results.find(frame=>frame.frameId===0)?.result;
  if(!result?.ok)throw Error((result?.error||'商品页未响应')+'；请打开对应商品确认访问状态后重试');
  if(result.data?.sku!==String(sku))throw Error('商品规格返回SKU不匹配，已丢弃');
  return result.data;
 };
}
