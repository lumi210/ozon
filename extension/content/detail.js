(() => {
 const node=(tag,text,parent,cls)=>{const el=document.createElement(tag);if(text!=null)el.textContent=text;if(cls)el.className=cls;parent?.appendChild(el);return el;};
 const fields=[['package_weight','重量','g'],['package_length','长','mm'],['package_width','宽','mm'],['package_height','高','mm'],['sell_price','实际售价','CNY'],['purchase_price','采购成本','CNY'],['commission_rate','平台佣金','%'],['china_fee','国内运费 / 代贴单','CNY'],['ad_rate','广告占比','%'],['other_rate','其他费用','%']];
 const number=new Intl.NumberFormat('zh-CN',{useGrouping:false,minimumFractionDigits:2,maximumFractionDigits:2}).format;
 function mount(parent,item,send){
  const box=node('div',null,parent,'calculator');const head=node('header',null,box);node('b','快速计算利润',head);const reset=node('button','重置',head);reset.type='button';
  const result=node('div','输入成本与尺寸后测算',box,'profit-summary');result.setAttribute('role','status');
  const form=node('form',null,box),grid=node('div',null,form,'calc-grid'),inputs={};
  const defaults={package_weight:item.detail?.metrics?.weight_g??'',package_length:item.detail?.metrics?.length_mm??'',package_width:item.detail?.metrics?.width_mm??'',package_height:item.detail?.metrics?.height_mm??'',sell_price:item.detail?.currency==='CNY'&&!item.errors?.some(e=>e.field==='price')?item.price:'',purchase_price:'',commission_rate:'',china_fee:'0',ad_rate:'0',other_rate:'0'};
  let config=[],request=0;const invalidate=()=>{request++;result.textContent='参数已变更，请重新测算';breakdown.replaceChildren();};
  for(const [key,label,unit] of fields){const wrap=node('label',label+' ('+unit+')',grid),input=node('input',null,wrap);input.type='number';input.min='0';input.step='any';input.required=true;input.setAttribute('aria-label',label+' ('+unit+')');input.value=defaults[key];input.oninput=invalidate;inputs[key]=input;}
  const taxLabel=node('label',null,grid);
  const taxToggle=node('input',null,taxLabel);
  taxToggle.type='checkbox';
  taxToggle.style.width='auto';
  taxLabel.appendChild(document.createTextNode(' 跨境增值税'));
  const rateLabel=node('label','增值税率 (%)',grid);
  const taxRate=node('input',null,rateLabel);
  taxRate.type='number';taxRate.min='0';taxRate.step='any';taxRate.required=true;
  taxRate.value='22';taxRate.disabled=true;
  taxToggle.onchange=()=>{taxRate.disabled=!taxToggle.checked;invalidate();};
  taxRate.oninput=invalidate;
  const wrap=node('label','跨境物流渠道',form),select=node('select',null,wrap);select.required=true;select.setAttribute('aria-label','跨境物流渠道');node('option','正在读取物流配置…',select).value='';select.onchange=invalidate;
  const submit=node('button','计算利润',form,'primary');submit.type='submit';submit.disabled=true;
  const breakdown=node('div',null,box,'breakdown');
  node('p','采购成本、国内运费、实际售价和预估利润用 CNY；费用明细用 RUB。佣金需按实际类目填写。',box,'note');
  reset.onclick=()=>{for(const [key,input] of Object.entries(inputs))input.value=defaults[key];taxToggle.checked=false;taxRate.value='22';taxRate.disabled=true;invalidate();};
  send({type:'DETAIL_CONFIG'}).then(rows=>{config=Array.isArray(rows)?rows:[];select.replaceChildren();node('option','请选择物流渠道',select).value='';for(const rule of config){const opt=node('option',rule.name||rule.code,select);opt.value=rule.code;}submit.disabled=!config.length;if(!config.length)result.textContent='暂无物流配置，请先在 ERP 管理后台配置';}).catch(e=>{select.replaceChildren();node('option','物流配置不可用',select).value='';result.textContent=e.message;});
  form.onsubmit=async event=>{event.preventDefault();const params=Object.fromEntries(Object.entries(inputs).map(([key,input])=>[key,input.value.trim()]));if(Object.values(params).some(v=>v===''||!Number.isFinite(Number(v))||Number(v)<0)){result.textContent='请完整填写有效的测算参数';return;}if(Number(params.package_weight)<=0||Number(params.sell_price)<=0||Number(params.commission_rate)+Number(params.ad_rate)+Number(params.other_rate)>=100){result.textContent='重量和售价须大于零，费率合计须小于 100%';return;}if(!config.some(r=>r.code===select.value)){result.textContent='请选择已配置的物流渠道';return;}
   const vat=taxToggle.checked?Number(taxRate.value):0;
   if(taxToggle.checked&&(!taxRate.value.trim()||!Number.isFinite(vat)||vat<0)){result.textContent='请填写有效的增值税率';return;}
   const otherRate=Number(params.other_rate)+vat;
   if(Number(params.commission_rate)+Number(params.ad_rate)+otherRate>=100){result.textContent='佣金、广告、其他费用与增值税率合计须小于 100%';return;}
   // The pricing API accepts cm and combines all additional sale-based fees in other_rate.
   const payload={...params,logistics:select.value,other_rate:String(otherRate),sell_price_currency:'CNY'};
   for(const key of ['package_length','package_width','package_height'])payload[key]=String(Number(params[key])/10);
   const seq=++request;submit.disabled=true;result.textContent='正在测算…';breakdown.replaceChildren();
   try{const data=await send({type:'CALCULATE',mode:'reverse',params:payload});if(seq!==request)return;const profitCny=Number(data.profit)*Number(data.fx_rate);result.textContent='预估利润 '+number(profitCny)+' CNY · 利润率 '+(Number(data.profit_rate)*100).toFixed(2)+'%';result.classList.toggle('loss',Number(data.profit)<0);
    const saleRub=Number(data.sell_price)>0?Number(data.sell_price):Number(params.sell_price)/Number(data.fx_rate);
    for(const [label,value] of [['采购成本',Number(params.purchase_price)/Number(data.fx_rate)],['国内运费 / 代贴单',Number(params.china_fee)/Number(data.fx_rate)],['平台佣金',data.commission],['跨境物流费',data.logistics_fee],['揽收 / 上门费',Number(data.pickup_fee)+Number(data.door_fee)],['广告费',saleRub*Number(params.ad_rate)/100],['其他费用',saleRub*Number(params.other_rate)/100]]){const r=node('div',null,breakdown,'row');node('span',label,r,'label');node('strong',number(value)+' RUB',r);}
    if(taxToggle.checked){const row=node('div',null,breakdown,'row');node('span','跨境增值税',row,'label');node('strong',number(saleRub*vat/100)+' RUB',row);}
    node('p','RUB → CNY 汇率：'+data.fx_rate+' · 更新：'+String(data.fx_updated_at||'未提供').slice(0,19),breakdown,'note');if(data.warning)node('p',data.warning,breakdown,'blocked');
   }catch(e){if(seq===request)result.textContent=e.message;}finally{submit.disabled=false;}
  };
  return {focus:()=>{box.scrollIntoView({behavior:'smooth',block:'start'});inputs.purchase_price.focus();}};
 }
 globalThis.OzonERPDetail={mount};
})();
