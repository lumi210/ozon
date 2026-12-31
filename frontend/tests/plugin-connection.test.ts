import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import vm from 'node:vm';
import ts from 'typescript';

function fixture(enabled=false){
 const values=new Map(enabled?[['ozon-plugin-enabled','1']]:[]);
 const timers=new Map<number,{fn:()=>void,ms:number}>();let sequence=0;
 const handlers:Record<string,Function>={},posted:any[]=[];
 const current={user:{id:'42'},access_token:'fixture'};
 const window:any={addEventListener:(name:string,fn:Function)=>handlers[name]=fn,postMessage:(msg:any)=>posted.push(msg),setTimeout:(fn:()=>void,ms:number)=>{const id=++sequence;timers.set(id,{fn,ms});return id;},setInterval:()=>0};window.top=window;
 const exports:any={};
 const context=vm.createContext({exports,require:(name:string)=>name==='vue'?{ref:(value:any)=>({value})}:{api:async()=>({}),session:()=>current},window,location:{origin:'https://erp.example'},sessionStorage:{getItem:(key:string)=>values.get(key),setItem:(key:string,value:string)=>values.set(key,value),removeItem:(key:string)=>values.delete(key)},crypto,Date,Map,atob,clearTimeout:(id:number)=>timers.delete(id)});
 const source=fs.readFileSync(new URL('../src/plugin.ts',import.meta.url),'utf8');
 vm.runInContext(ts.transpileModule(source,{compilerOptions:{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}}).outputText,context);
 exports.initPluginBridge();
 const event=(data:any)=>handlers.message({origin:'https://erp.example',source:window,data:{source:'erp-plugin',...data}});
 const pong=()=>event({type:'PONG',ok:true,data:{version:'1.9.28'}});
 return {exports,event,pong,posted,timers,values};
}
test('manual and heartbeat connections share one handshake and wait for its acknowledgement',async()=>{
 const f=fixture(true);await f.pong();
 const first=f.exports.connectPlugin(),second=f.exports.connectPlugin();
 assert.equal(first,second);await f.pong();
 const calls=f.posted.filter(m=>m.type==='CONNECT');assert.equal(calls.length,1);assert.equal(f.exports.pluginState.value.connecting,true);assert.equal(f.exports.pluginState.value.sessionSent,false);
 await f.event({type:'RESULT',id:calls[0].id,ok:true,data:{version:'1.9.28'}});await first;
 assert.equal(f.exports.pluginState.value.connecting,false);assert.equal(f.exports.pluginState.value.sessionSent,true);assert.equal(f.values.get('ozon-plugin-enabled'),'1');
});
test('a timed out handshake allows a new explicit retry with an actionable message',async()=>{
 const f=fixture();await f.pong();const request=f.exports.connectPlugin();
 const rejected=assert.rejects(request,/重新加载插件/);
 [...f.timers.values()].find(t=>t.ms===30000)!.fn();await rejected;
 assert.equal(f.exports.pluginState.value.connecting,false);assert.equal(f.exports.pluginState.value.sessionSent,false);
 const retry=f.exports.connectPlugin(),call=f.posted.filter(m=>m.type==='CONNECT').at(-1);
 await f.event({type:'RESULT',id:call.id,ok:true});await retry;assert.equal(f.exports.pluginState.value.sessionSent,true);
});
test('disconnect while connecting cannot be undone by a late connection acknowledgement',async()=>{
 const f=fixture();await f.pong();const request=f.exports.connectPlugin();const rejected=assert.rejects(request,/连接状态已变更/);
 const connect=f.posted.find(m=>m.type==='CONNECT');const disconnect=f.exports.disconnectPlugin();const call=f.posted.find(m=>m.type==='DISCONNECT');
 await f.event({type:'RESULT',id:call.id,ok:true});await disconnect;
 await f.event({type:'RESULT',id:connect.id,ok:true});await rejected;assert.equal(f.exports.pluginState.value.sessionSent,false);assert.equal(f.values.has('ozon-plugin-enabled'),false);
});
