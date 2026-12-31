import test from 'node:test';
import assert from 'node:assert/strict';
import { api } from '../admin/api.ts';

test('admin API distinguishes uncertain writes from failed reads without replaying requests', async () => {
  const originalFetch = globalThis.fetch;
  const originalLocation = Object.getOwnPropertyDescriptor(globalThis, 'location');
  const originalStorage = Object.getOwnPropertyDescriptor(globalThis, 'sessionStorage');
  Object.defineProperty(globalThis, 'location', { configurable:true, value:{origin:'https://erp.example'} });
  Object.defineProperty(globalThis, 'sessionStorage', { configurable:true, value:{getItem:()=>null} });
  let calls = 0;
  try {
    globalThis.fetch = async () => { calls++; throw new DOMException('signal timed out', 'TimeoutError'); };
    await assert.rejects(api('/admin.api.vip/save_plan', {code:'test'}, 'POST'), /尚不能确认是否保存成功.*刷新列表/);
    assert.equal(calls, 1);
    await assert.rejects(api('/admin.api.vip/plans'), /管理服务响应超时/);
    globalThis.fetch = async () => ({text:async()=>{throw new DOMException('timeout','TimeoutError');}} as Response);
    await assert.rejects(api('/admin.api.vip/save_plan', {}, 'POST'), /尚不能确认是否保存成功/);
    globalThis.fetch = async () => { throw new TypeError('Failed to fetch'); };
    await assert.rejects(api('/admin.api.vip/save_plan', {}, 'POST'), /连接中断.*避免重复提交/);
  } finally {
    globalThis.fetch = originalFetch;
    if (originalLocation) Object.defineProperty(globalThis,'location',originalLocation); else Reflect.deleteProperty(globalThis,'location');
    if (originalStorage) Object.defineProperty(globalThis,'sessionStorage',originalStorage); else Reflect.deleteProperty(globalThis,'sessionStorage');
  }
});
