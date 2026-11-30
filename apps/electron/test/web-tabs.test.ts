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
  const emit = (ev: string) => [...(on.get(ev) ?? [])].forEach((f) => f());
  const calls: [string, Record<string, unknown>][] = [];
  const served: string[] = [];
  const tabs = new WebTabs(ORIGIN, {
    page: (id) => (id === 3 ? page : null),
    endpoints: {
      serve: async () => (served.push('serve'), 'http://127.0.0.1:4100/tok'),
      drop: () => void served.push('drop'),
    },
    call: async (method, params) => void calls.push([method, params]),
  });
  const told = () => calls.map(([m, p]) => [m, p.tab, p.url, p.title, p.endpoint]);
  return { tabs, s, emit, calls, served, told, listeners: () => [...on.values()].reduce((n, x) => n + x.size, 0) };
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
  assert.equal(u.listeners(), 4);
});
