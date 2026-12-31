export type RichNode = Record<string, any>;
export type RichModule = { key:string; kind:string; node:RichNode };
export const richKinds=[
 {key:'image',name:'图片',count:1,type:'roll'}, {key:'billboard',name:'图文',count:1,type:'billboard'},
 {key:'chess',name:'左右图文',count:2,type:'chess'}, {key:'two',name:'双组图文',count:2,type:'tileXL'},
 {key:'three',name:'三组图文',count:3,type:'tileL'}, {key:'four',name:'四组图文',count:4,type:'tileM'},
 {key:'grid',name:'网格图文',count:4,type:'tileSecondary'}, {key:'text',name:'文本',count:0},
 {key:'list',name:'列表',count:0}, {key:'video',name:'视频',count:0}, {key:'table',name:'参数表',count:0}
];
export const richText=(text='')=>({content:text.split('\n'),size:'size2',align:'left',color:'color1'});
export function readRichText(value:any):string {
 if(!value)return '';if(Array.isArray(value.content))return value.content.join('\n');
 return (value.items||[]).map((i:RichNode)=>i.type==='br'?'\n':i.content||'').join('');
}
export function writeRichText(node:RichNode,key:string,value:string){
 const old=node[key]||richText();
 node[key]=Array.isArray(old.content)?{...old,content:value.split('\n')}:{...old,items:[{type:'text',content:value}]};
}
export function newRichModule(kind:string):RichModule {
 const spec=richKinds.find(k=>k.key===kind);if(!spec)throw Error('未知富内容模块');
 let node:RichNode;
 if(spec.count){node={widgetName:'raShowcase',type:spec.type,blocks:Array.from({length:spec.count},()=>({img:{src:'',srcMobile:'',alt:'',position:'width_full',positionMobile:'width_full'},...(kind==='image'?{}:{title:{...richText(),size:'size4'},text:richText()})}))};}
 else if(kind==='video')node={widgetName:'raVideo',type:'embedded',width:1280,height:720,sources:[{src:'',type:'video/mp4'}]};
 else node={widgetName:'raTextBlock',theme:'primary',padding:'type2',gapSize:'m',title:{...richText(),size:'size4'},text:richText()};
 return {key:crypto.randomUUID(),kind,node};
}
export function parseRichContent(value:string):{root:RichNode;modules:RichModule[]} {
 if(!value.trim())return {root:{version:0.3,content:[]},modules:[]};
 const root=JSON.parse(value);if(!root||Array.isArray(root)||!Array.isArray(root.content))throw Error('富内容 JSON 须包含 content 模块数组');
 return {root,modules:root.content.map((node:RichNode)=>{
  let kind='unknown';
  if(node?.widgetName==='raShowcase' && Array.isArray(node.blocks) && node.blocks.every((b:RichNode)=>b?.img&&typeof b.img==='object'))kind=richKinds.find(k=>k.type===node.type)?.key||'unknown';
  else if(node?.widgetName==='raTextBlock')kind='text';else if(node?.widgetName==='raVideo'&&node.type==='embedded'&&Array.isArray(node.sources)&&node.sources[0])kind='video';
  return {key:crypto.randomUUID(),kind,node:node||{}};
 })};
}
export function richURL(value:string){try{const u=new URL(value);return ['http:','https:'].includes(u.protocol)&&!u.username&&!u.password;}catch{return false;}}
export function serializeRichContent(root:RichNode,modules:RichModule[],validate=true):string {
 if(modules.length>100)throw Error('富内容最多 100 个模块');
 for(const [i,m]of modules.entries()){
  if(!validate)continue;
  if(m.kind!=='unknown'&&m.node.widgetName==='raShowcase')for(const b of m.node.blocks||[]){if(!richURL(b.img?.src||''))throw Error(`第 ${i+1} 个模块：请上传图片或填写有效图片链接`);if(b.img.srcMobile&&!richURL(b.img.srcMobile))throw Error(`第 ${i+1} 个模块：手机图片链接无效`);}
  if(m.kind==='video'&&!(m.node.sources||[]).some((s:RichNode)=>richURL(s.src||'')))throw Error(`第 ${i+1} 个模块：请上传视频或填写有效视频链接`);
 }
 return JSON.stringify({...root,version:root.version??0.3,content:modules.map(m=>m.node)},null,2);
}
