import { test } from 'node:test';
import assert from 'node:assert/strict';
import { DebugLeases } from '#src/debug-lease.ts';
import { followPasskeys, PASSKEY_BINDING, PASSKEY_SCRIPT, type PasskeyPage } from '#src/web-passkey.ts';

type Listener = (...message: [e: unknown, method: string, params: unknown, sessionId?: string]) => void;

function setup(waits: boolean) {
  const s = { attached: false, sent: [] as string[], listeners: new Set<Listener>(), detached: new Set<() => void>() };
  const page = {
    isDestroyed: () => false,
    debugger: {
      isAttached: () => s.attached,
      attach: () => void (s.attached = true),
      detach: () => void (s.attached = false),
      on: (ev: string, f: Listener) => void (ev === 'message' ? s.listeners.add(f) : s.detached.add(f as () => void)),
      removeListener: (ev: string, f: Listener) => {
        s.listeners.delete(f);
        s.detached.delete(f as () => void);
      },
      sendCommand: async (method: string, params?: { expression?: string }) => {
        s.sent.push(method);
        return method === 'Runtime.evaluate' && params?.expression === PASSKEY_SCRIPT ? { result: { value: waits } } : {};
      },
    },
  } as unknown as PasskeyPage & { isDestroyed(): boolean };
  const emit = (method: string, params: unknown, sessionId?: string) => [...s.listeners].forEach((f) => f({}, method, params, sessionId));
  return { s, page, emit };
}

test("a watched page's passkey request is told at the start, at each change and at the stop, and a page left waits on none", async () => {
  const { s, page, emit } = setup(true);
  const told: boolean[] = [];
  const stop = followPasskeys(page, (p) => told.push(p), new DebugLeases());
  await new Promise((r) => setImmediate(r));
  assert.deepEqual(s.sent, ['Page.enable', 'Runtime.addBinding', 'Page.addScriptToEvaluateOnNewDocument', 'Runtime.evaluate']);
  assert.deepEqual(told, [true], 'the page waits on one already');
  emit('Runtime.bindingCalled', { name: PASSKEY_BINDING, payload: 'true' });
  emit('Runtime.bindingCalled', { name: 'other', payload: 'false' });
  emit('Runtime.bindingCalled', { name: PASSKEY_BINDING, payload: 'false' }, 'a frame of its own');
  emit('Page.frameNavigated', { frame: { id: 'f', parentId: 'main' } });
  assert.deepEqual(told, [true], 'nothing new');
  emit('Page.frameNavigated', { frame: { id: 'main' } });
  emit('Runtime.bindingCalled', { name: PASSKEY_BINDING, payload: 'true' });
  assert.deepEqual(told, [true, false, true]);
  stop();
  assert.deepEqual(told, [true, false, true, false], 'a watch that ends leaves no request behind');
  assert.equal(s.detached.size, 0);
  assert.equal(s.attached, false, 'the lease is given back');
  assert.equal(s.listeners.size, 0);
  emit('Runtime.bindingCalled', { name: PASSKEY_BINDING, payload: 'true' });
  assert.equal(told.length, 4);
});

test('a page whose developer tools take its debugger is said to wait on nothing, as nothing more is heard of it', async () => {
  const { s, page } = setup(true);
  const told: boolean[] = [];
  followPasskeys(page, (p) => told.push(p), new DebugLeases());
  await new Promise((r) => setImmediate(r));
  [...s.detached].forEach((f) => f());
  assert.deepEqual(told, [true, false]);
});

test('a page whose debugger another holds is watched without its passkey requests', () => {
  const { page } = setup(false);
  const throwing = {
    take: () => {
      throw new Error("the page's developer tools are open");
    },
  } as unknown as DebugLeases;
  const told: boolean[] = [];
  followPasskeys(page, (p) => told.push(p), throwing)();
  assert.deepEqual(told, []);
});
