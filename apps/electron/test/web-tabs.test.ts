import { test } from 'node:test';
import assert from 'node:assert/strict';
import { WebTabs, type TabPage } from '#src/web-tabs.ts';

const ORIGIN = 'http://127.0.0.1:5000';
const host = {};
const caller = { senderFrame: { url: `${ORIGIN}/`, parent: null }, sender: host };

function setup() {
  const on = new Map<string, Set<() => void>>();
  const s = { url: 'https://example.com/', title: 'Example', destroyed: false };
  const page = {
    id: 3,
    hostWebContents: host,
    getType: () => 'webview',
    isDestroyed: () => s.destroyed,
    getURL: () => s.url,
    getTitle: () => s.title,
    on: (ev: string, f: () => void) => void (on.get(ev) ?? on.set(ev, new Set()).get(ev)!).add(f),
    removeListener: (ev: string, f: () => void) => void on.get(ev)?.delete(f),
  } as unknown as TabPage;
  const emit = (ev: string, input?: { type: string }) =>
    [...(on.get(ev) ?? [])].forEach((f) => (f as (e: unknown, i?: unknown) => void)({}, input));
  const calls: [string, Record<string, unknown>][] = [];
  const served: string[] = [];
  const forwarded: string[] = [];
  const agentActs = { on: false };
  const scripts: string[] = [];
  (page as unknown as { executeJavaScript: (c: string) => Promise<void> }).executeJavaScript = async (c) => void scripts.push(c);
  const tabs = new WebTabs(ORIGIN, {
    page: (id) => (id === 3 ? page : null),
    endpoints: {
      serve: async () => (served.push('serve'), 'http://127.0.0.1:4100/tok'),
      drop: () => void served.push('drop'),
      acting: () => agentActs.on,
    },
    call: async (method, params) => void calls.push([method, params]),
    forward: (n) => void forwarded.push(n.kind),
  });
  const told = () => calls.map(([m, p]) => [m, p.tab, p.url, p.title, p.endpoint]);
  return {
    tabs,
    s,
    emit,
    calls,
    served,
    forwarded,
    agentActs,
    scripts,
    told,
    listeners: () => [...on.values()].reduce((n, x) => n + x.size, 0),
  };
}

test('a tab is told to the daemon with its endpoint, again on each change and connect, and dropped when its page goes', async () => {
  const t = setup();
  assert.deepEqual(await t.tabs.show(caller, { tab: 'w1', id: 3 }), { ok: true });
  t.s.title = 'Signed in';
  t.emit('page-title-updated');
  t.tabs.tellAll();
  t.s.destroyed = true;
  t.emit('destroyed');
  assert.deepEqual(t.told(), [
    ['webtab.set', 'w1', 'https://example.com/', 'Example', 'http://127.0.0.1:4100/tok'],
    ['webtab.set', 'w1', 'https://example.com/', 'Signed in', 'http://127.0.0.1:4100/tok'],
    ['webtab.set', 'w1', 'https://example.com/', 'Signed in', 'http://127.0.0.1:4100/tok'],
    ['webtab.drop', 'w1', undefined, undefined, undefined],
  ]);
  assert.deepEqual(t.served, ['serve', 'drop']);
  assert.ok(t.calls.every(([, p]) => typeof p.request_id === 'string'));
});

test('the window says a tab is gone; only the app window, about one of its own web tab pages, is heard', async () => {
  const t = setup();
  await t.tabs.show(caller, { tab: 'w1', id: 3 });
  assert.deepEqual(await t.tabs.show(caller, { tab: 'w1', id: null }), { ok: true });
  assert.equal(t.listeners(), 0);
  assert.deepEqual(t.told().at(-1), ['webtab.drop', 'w1', undefined, undefined, undefined]);
  const n = t.calls.length;
  const framed = { senderFrame: { url: `${ORIGIN}/`, parent: {} }, sender: host };
  for (const [who, arg] of [
    [framed, { tab: 'w1', id: 3 }],
    [
      { ...caller, sender: {} },
      { tab: 'w1', id: 3 },
    ],
    [caller, { tab: 'w1', id: 4 }],
    [caller, { tab: '', id: 3 }],
  ] as const)
    assert.equal((await t.tabs.show(who, arg)).ok, false, JSON.stringify(arg));
  assert.equal(t.calls.length, n);
});

test('a tab closed, or shown again, while its endpoint is being made is not told, and nothing of it is left', async () => {
  const t = setup();
  const going = t.tabs.show(caller, { tab: 'w1', id: 3 });
  await t.tabs.show(caller, { tab: 'w1', id: null });
  await going;
  assert.deepEqual(t.told(), []);
  assert.deepEqual([t.served, t.listeners()], [['serve', 'drop'], 0]);
  const u = setup();
  await Promise.all([u.tabs.show(caller, { tab: 'w1', id: 3 }), u.tabs.show(caller, { tab: 'w1', id: 3 })]);
  assert.deepEqual(u.told(), [['webtab.set', 'w1', 'https://example.com/', 'Example', 'http://127.0.0.1:4100/tok']]);
  assert.deepEqual(u.served, ['serve', 'serve']);
  assert.equal(u.listeners(), 6, "the page events and the person's press and key");
});

test('the page is served anew when the agent driving it changes, and a tab opened for an ask carries that ask once', async () => {
  const t = setup();
  t.tabs.ready(caller);
  await t.tabs.show(caller, { tab: 'w1', id: 3, open: 'o1' });
  t.tabs.notice({ kind: 'webtab_user', tab: 'w1', agent: 'gp.ann' });
  await new Promise((r) => setImmediate(r));
  t.tabs.notice({ kind: 'webtab_user', tab: 'w1', agent: 'gp.ann' }); // the same agent again: nothing new
  await new Promise((r) => setImmediate(r));
  assert.deepEqual(t.served, ['serve', 'drop', 'serve']);
  const sets = t.calls.filter(([m]) => m === 'webtab.set').map(([, p]) => p.open ?? null);
  assert.deepEqual(sets, ['o1', null]);
  assert.equal(t.calls[0]![0], 'webtab.serve');
  assert.deepEqual(t.forwarded, ['webtab_user', 'webtab_user']);
});

test("the person's press or key on a driven page holds the agent once until Continue and cuts its connection; the agent's own input holds nothing", async () => {
  const t = setup();
  await t.tabs.show(caller, { tab: 'w1', id: 3 });
  const held = () => t.calls.filter(([m]) => m === 'webtab.held').length;
  const tick = () => new Promise((r) => setImmediate(r));
  t.emit('before-input-event', { type: 'keyDown' });
  assert.equal(held(), 0, 'no agent drives it');
  assert.equal(t.scripts.length, 1, 'a key of the person marks the field it lands in, driven or not');
  t.tabs.notice({ kind: 'webtab_user', tab: 'w1', agent: 'gp.ann' });
  await tick();
  t.agentActs.on = true;
  t.emit('before-mouse-event', { type: 'mouseDown' });
  t.emit('before-input-event', { type: 'keyDown' });
  assert.equal(held(), 0, "the agent's own input");
  t.agentActs.on = false;
  t.emit('before-mouse-event', { type: 'mouseMove' });
  assert.equal(held(), 0, 'a move is no use of the page');
  const servedBefore = t.served.length;
  t.emit('before-input-event', { type: 'keyDown' });
  t.emit('before-mouse-event', { type: 'mouseDown' });
  await tick();
  assert.equal(held(), 1, 'told once while held');
  assert.ok(t.forwarded.includes('webtab_held'), 'the window is told, for its paused bar');
  assert.deepEqual(t.served.slice(servedBefore), ['drop', 'serve'], 'the page is served anew: the agent connection ends');
  await t.tabs.resume(caller, { tab: 'w1' });
  t.emit('before-mouse-event', { type: 'mouseDown' });
  assert.equal(held(), 2, 'after Continue the next press holds again');
});

test('Continue goes to the daemon only from the app window', async () => {
  const t = setup();
  assert.deepEqual(await t.tabs.resume(caller, { tab: 'w1' }), { ok: true });
  const other = { senderFrame: { url: 'https://evil.example/', parent: null }, sender: host };
  assert.equal((await t.tabs.resume(other, { tab: 'w1' })).ok, false);
  assert.equal(t.tabs.ready(other).ok, false);
  assert.deepEqual(
    t.calls.map(([m]) => m),
    ['webtab.continue'],
  );
});

test('a window that goes tells the daemon the app no longer serves web tabs', () => {
  const t = setup();
  t.tabs.unready();
  assert.deepEqual(
    t.calls.map(([m, p]) => [m, p.stop]),
    [['webtab.serve', true]],
  );
});

test('a daemon connection that drops ends the endpoint of the agent driving a tab', async () => {
  const t = setup();
  await t.tabs.show(caller, { tab: 'w1', id: 3 });
  t.tabs.notice({ kind: 'webtab_user', tab: 'w1', agent: 'gp.ann' });
  await new Promise((r) => setImmediate(r));
  const n = t.served.length;
  t.tabs.forget();
  await new Promise((r) => setImmediate(r));
  assert.deepEqual(t.served.slice(n), ['drop', 'serve']);
});
