import {test} from 'node:test';
import assert from 'node:assert/strict';
import {isChunkLoadError,recoverRelease} from '../src/release-recovery.ts';

test('release recovery preserves login and device data and retries once',()=>{
 const values=new Map<string,string>([['ozon-workspace-session','keep-session'],['ozon-workspace-device','keep-device']]);
 const destinations:string[]=[];
 Object.defineProperty(globalThis,'location',{configurable:true,value:{origin:'https://erp.example',pathname:'/login',search:'',hash:'',replace:(url:string)=>destinations.push(url)}});
 Object.defineProperty(globalThis,'navigator',{configurable:true,value:{onLine:true}});
 Object.defineProperty(globalThis,'sessionStorage',{configurable:true,value:{getItem:(key:string)=>values.get(key)||null,setItem:(key:string,value:string)=>values.set(key,value)}});
 const error=new Error('Failed to fetch dynamically imported module: /assets/Workspace-old.js');
 assert.equal(recoverRelease(error,'/product/online?keyword=box'),true);
 assert.match(destinations[0]!,/^\/product\/online\?keyword=box&_app_update=\d+$/);
 assert.equal(recoverRelease(error,'/dashboard'),false);
 assert.equal(values.get('ozon-workspace-session'),'keep-session');
 assert.equal(values.get('ozon-workspace-device'),'keep-device');
 assert.equal(isChunkLoadError(new Error('账号或密码错误')),false);
 values.delete('ozon-release-recovery');
 Object.defineProperty(globalThis,'navigator',{configurable:true,value:{onLine:false}});
 assert.equal(recoverRelease(error),false);
});
