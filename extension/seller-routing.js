// Explicit seller origins only: Lotmi is the migrated China seller portal.
export const SELLER_PATTERNS=['https://seller.ozon.ru/*','https://seller.ozonru.cn/*','https://seller.lotmi.cn/*'];
export function sellerOrigin(value){
  try{const u=new URL(value);return ['https://seller.ozon.ru','https://seller.ozonru.cn','https://seller.lotmi.cn'].includes(u.origin)?u.origin:'';}catch{return '';}
}
// A tab is not an account: several pages can share one seller session.
export function sellerGroups(probes) {
  const groups=new Map();
  for(const probe of probes){
    const {tab,context}=probe;
    if(!Number.isInteger(tab?.id)||!sellerOrigin(context?.origin)||!/^\d{1,30}$/.test(context?.company||''))continue;
    if(sellerOrigin(tab.url)!==context.origin)continue;
    const key=[context.origin,context.company,tab.cookieStoreId||'',tab.incognito?'private':'normal'].join('|');
    if(!groups.has(key))groups.set(key,{key,origin:context.origin,company:context.company,tabs:[]});
    groups.get(key).tabs.push(tab);
  }
  for(const group of groups.values())group.tabs.sort((a,b)=>Number(!!b.active)-Number(!!a.active)||(b.lastAccessed||0)-(a.lastAccessed||0)||a.id-b.id);
  return [...groups.values()];
}
export function chooseSellerGroup(groups,selected) {
  if(selected){const group=groups.find(g=>g.key===selected);if(!group)throw Error('所选卖家公司已退出或已切换，请重新选择卖家数据来源');return group;}
  if(groups.length===1)return groups[0];
  if(groups.length>1)throw Error('检测到不同卖家公司，请点击「选择卖家数据来源」指定一个公司；同公司多个页面无需关闭');
  throw Error('未找到已登录的卖家公司，请刷新卖家后台并确认已选择公司');
}
