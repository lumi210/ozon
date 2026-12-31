import test from 'node:test';
import assert from 'node:assert/strict';
import { migrateEndpoint, PREVIOUS_ERP } from '../endpoint-migration.js';
import { DEFAULT_ERP, hash } from '../shared.js';

function fixture(saved) {
  const local={...saved},session={connection:{key:'1:0',tabId:5},sellerSource:{old:'company'}},calls=[];
  const store=data=>({get:async keys=>Object.fromEntries(keys.filter(k=>k in data).map(k=>[k,data[k]])),set:async value=>Object.assign(data,value),remove:async keys=>(Array.isArray(keys)?keys:[keys]).forEach(k=>delete data[k])});
  return {local,session,calls,browser:{storage:{local:store(local),session:store(session)},alarms:{clearAll:async()=>calls.push('alarms')},scripting:{unregisterContentScripts:async()=>calls.push('scripts')}}};
}
test('retired production endpoint upgrades versioned settings, preserves account rules and revokes authorization',async()=>{
  const oldKey='collectionRules:'+await hash(PREVIOUS_ERP+'\n1:0'),newKey='collectionRules:'+await hash(DEFAULT_ERP+'\n1:0');
  const f=fixture({apiBase:PREVIOUS_ERP,endpointVersion:1,accountKey:'1:0',collectCount:12,showPanel:false,[oldKey]:[{name:'轻小商品'}],sellerJob:{private:true}});
  await migrateEndpoint(f.browser);
  assert.equal(f.local.apiBase,DEFAULT_ERP);assert.equal(f.local.endpointVersion,2);assert.deepEqual(f.local[newKey],[{name:'轻小商品'}]);
  assert.equal(f.local.accountKey,undefined);assert.equal(f.local.sellerJob,undefined);assert.equal(f.session.connection,undefined);assert.equal(f.session.sellerSource,undefined);
  assert.equal(f.local.collectCount,12);assert.equal(f.local.showPanel,false);assert.deepEqual(f.calls,['alarms','scripts']);
  await migrateEndpoint(f.browser);assert.equal(f.calls.length,2);
});
test('independent ERP settings and explicit localhost settings retain their connections',async()=>{
  for(const apiBase of ['https://independent.example','http://localhost:5173',DEFAULT_ERP]){
    const f=fixture({apiBase,endpointVersion:1,accountKey:'1:0'});await migrateEndpoint(f.browser);
    assert.equal(f.local.apiBase,apiBase);assert.equal(f.session.connection.key,'1:0');assert.deepEqual(f.calls,[]);
  }
});
test('migration never overwrites existing destination rules',async()=>{
  const oldKey='collectionRules:'+await hash(PREVIOUS_ERP+'\n1:0'),newKey='collectionRules:'+await hash(DEFAULT_ERP+'\n1:0');
  const f=fixture({apiBase:PREVIOUS_ERP,endpointVersion:1,accountKey:'1:0',[oldKey]:[{name:'old'}],[newKey]:[{name:'new'}]});
  await migrateEndpoint(f.browser);assert.equal(f.local[newKey][0].name,'new');
});
