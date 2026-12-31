// Read the report already loaded by the seller application. No requests or store writes.
(() => {
  const allowed=new Set(('sku id itemId item_id name title itemName item_name image imageUrl image_url primaryImage brand brandName offerId offer_id sellerSku salesSchema sales_schema fulfillment scheme recommendation suggestion advice recommendationText category1 category2 category3 soldSum sold_sum orderedAmount ordered_amount revenue gmv sumGmv sum_gmv soldCount sold_count orderedQty ordered_qty qtyOrdered soldSumMinPrice soldSumMin gmvShare gmv_share abc abcCategory abcGroup views qtyView qty_view totalViews total_views viewCount convViewToClick conv_view_to_click ctr positionCategory position_category searchPosition search_position positionSearch avgPosition qtyViewSearch qty_view_search hitsViewSearch hits_view_search searchViews search_views sessionCountSearch session_count_search convToCartSearch conv_to_cart_search qtySearchToCart convSearchToCard qtyViewPdp qty_view_pdp hitsViewPdp hits_view_pdp cardViews card_views convToCartPdp conv_to_cart_pdp conv_tocart_pdp cardCartRate card_cart_rate canceledQty canceled_qty canceledCount qtyCanceled cancels returnedQty returned_qty returnedCount qtyReturned returns qtyCart qty_cart cartCount cart_count convViewToOrder conv_view_to_order conversionRate conversion_rate rating').split(' '));
  const containers=new Set(['product','metrics','sales','salesFunnel','sales_funnel']);
  const forbidden=/^(?:premium|subscription|authorization|token|cookie|password|secret|user|account|chart|series)/i;
  const day=v=>typeof v==='string'&&/^\d{4}-\d{2}-\d{2}(?:T.*)?$/.test(v)&&!Number.isNaN(Date.parse(v))?v.slice(0,10):'';
  function prune(row,depth=0){
    const result={};
    for(const [key,value] of Object.entries(row)){
      if(containers.has(key)&&value&&typeof value==='object'&&!Array.isArray(value)&&depth===0)result[key]=prune(value,1);
      else if(allowed.has(key)){
        if(['string','number','boolean'].includes(typeof value)||value===null)result[key]=typeof value==='string'?value.slice(0,1000):value;
        else if(value&&typeof value==='object'&&!Array.isArray(value)){
          const blocked=value.locked||value.hidden||value.masked||value.isLocked||value.isHidden||value.available===false;
          result[key]=Object.fromEntries((blocked?['locked','hidden','masked','isLocked','isHidden','available']:['value','available']).filter(k=>['string','number','boolean'].includes(typeof value[k])||value[k]===null).map(k=>[k,value[k]]));
        }
      }
    }
    return result;
  }
  function describeLoaded(){
    const app=document.querySelector('#app');
    const store=app?.__vue__?.$store||app?.__vue_app__?.config?.globalProperties?.$store;
    const root=store?.state?.analytics?.graphs;
    const report=root?.graphsV3||root;
    const safeKeys=o=>o&&typeof o==='object'?Object.keys(o).filter(k=>!forbidden.test(k)).slice(0,30):[];
    return {stage:!store?'no_application_state':!report?'no_product_report':'report_available',keys:safeKeys(report),tableKeys:safeKeys(report?.table),page:location.pathname};
  }
  function readLoaded(){
    if(!/^\/app\/analytics\/graphs(?:\/|$)/.test(location.pathname||''))return null;
    const app=document.querySelector('#app');
    const store=app?.__vue__?.$store||app?.__vue_app__?.config?.globalProperties?.$store;
    const graphs=store?.state?.analytics?.graphs;
    const root=graphs?.graphsV3||graphs;
    if(!root||typeof root!=='object')return null;
    const nodes=[],seen=new Set();
    const walk=(o,depth=0)=>{
      if(!o||typeof o!=='object'||seen.has(o)||depth>4||nodes.length>=120)return;
      seen.add(o);nodes.push(o);
      if(Array.isArray(o))return;
      for(const [key,value] of Object.entries(o))if(!forbidden.test(key))walk(value,depth+1);
    };
    walk(root);
    const rangeOf=o=>{
      const from=day(o?.date_from||o?.dateFrom||o?.from),to=day(o?.date_to||o?.dateTo||o?.to);
      return from&&to?{from,to}:null;
    };
    const objects=nodes.filter(o=>!Array.isArray(o));
    if(objects.some(o=>o.loading===true||o.isLoading===true||o.isFetching===true||o.pending===true||['loading','pending'].includes(o.status)))return null;
    const ranges=objects.map(rangeOf).filter(Boolean);
    const range=ranges.length&&ranges.every(r=>r.from===ranges[0].from&&r.to===ranges[0].to)?ranges[0]:null;
    let rows;
    for(const node of nodes){
      if(!Array.isArray(node)||!node.length||node.length>2000)continue;
      const candidates=node.filter(row=>row&&typeof row==='object'&&!Array.isArray(row));
      if(candidates.length!==node.length||!candidates.every(row=>/^\d{5,20}$/.test(String(row.sku??row.product?.sku??''))))continue;
      rows=candidates.map(row=>prune(row));break;
    }
    if(!rows)return null;
    // Filters keep captures from different visible report settings separate.
    const filters={};
    for(const key of ['filter','filters','period','dateRange','date_range','dateFrom','dateTo']){
      const value=root[key];
      if(value!=null){
        try{filters[key]=JSON.parse(JSON.stringify(value,(k,v)=>forbidden.test(k)?undefined:v));}catch{}
      }
    }
    return {rows,range,filters};
  }
  globalThis.OzonERPEyeReport={readLoaded,describeLoaded};
})();
