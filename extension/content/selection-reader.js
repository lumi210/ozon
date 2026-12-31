(() => {
 globalThis.OzonERPReadSelectionDetails=async function(sku,fetcher=fetch,origin='https://www.ozon.ru'){
  if(!/^\d{5,20}$/.test(String(sku))||origin!=='https://www.ozon.ru')throw Error('商品规格来源无效');
  const path='/product/'+sku+'/';
  async function read(suffix){
   const response=await fetcher(origin+'/api/entrypoint-api.bx/page/json/v2?url='+encodeURIComponent(path+suffix),{credentials:'include',redirect:'error',signal:AbortSignal.timeout(12000)});
   if(!response.ok)throw Error('商品规格读取失败（'+response.status+'），请在同一浏览器打开该商品确认访问状态');
   const text=await response.text();if(text.length>5e6)throw Error('商品规格响应过大');
   let data;try{data=JSON.parse(text);}catch{throw Error('商品规格未返回JSON，请打开商品页面检查平台验证');}
   const gallery=Object.entries(data.widgetStates||{}).find(([key])=>key==='webGallery'||key.startsWith('webGallery-'))?.[1];
   let gallerySKU;try{gallerySKU=(typeof gallery==='string'?JSON.parse(gallery):gallery)?.sku;}catch{}
   let urlSKU;try{urlSKU=new URL(data.pageInfo?.url||'',origin).pathname.match(/\/product\/(?:[^/]*-)?([0-9]+)(?:\/|$)/)?.[1];}catch{}
   if(String(gallerySKU)!==String(sku)&&urlSKU!==String(sku))throw Error('商品规格未确认当前SKU，已停止合并');
   return globalThis.OzonERPData.widgetProduct(data,String(sku),origin+path);
  }
  let product=await read(''),warning='';
  if(product.metrics.weight_g==null){try{const extra=await read('features/');if(extra.metrics.weight_g!=null)product.metrics={...product.metrics,weight_g:extra.metrics.weight_g,weight_basis:extra.metrics.weight_basis};}catch(e){warning=e.message;}}
  if(product.metrics.weight_g==null&&!warning)warning='平台商品规格未提供明确重量';
  return {sku:String(sku),weight_g:product.metrics.weight_g??null,weight_basis:product.metrics.weight_basis||'',image:product.images?.[0]||'',current_price:product.currency==='RUB'?product.price:null,warning,source:'ozon_product'};
 };
})();
