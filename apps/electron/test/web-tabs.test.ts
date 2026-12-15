import { test } from 'node:test';
import assert from 'node:assert/strict';
import { followHost } from '#src/web-hold.ts';
import type { WebSocket } from 'ws';
import { USED_MS, WebTabs, type TabPage } from '#src/web-tabs.ts';

const ORIGIN = 'http://127.0.0.1:5000';
const host = {};
const caller = { senderFrame: { url: `${ORIGIN}/`, parent: null }, sender: host };

function setup() {
  const on = new Map<string, Set<() => void>>();
  const s = { url: 'https://example.com/', title: 'Example', destroyed: false, back: false, forward: false, loading: false };
  const moves: string[] = [];
  const page = {
    id: 3,
    hostWebContents: host,
    getType: () => 'webview',
    isDestroyed: () => s.destroyed,
    getURL: () => s.url,
    getTitle: () => s.title,
    isLoading: () => s.loading,
    navigationHistory: {
      canGoBack: () => s.back,
      canGoForward: () => s.forward,
      goBack: () => void moves.push('back'),
      goForward: () => void moves.push('forward'),
    },
    executeJavaScriptInIsolatedWorld: async () => false,
    reload: () => void moves.push('reload'),
    stop: () => void moves.push('stop'),
    loadURL: (url: string) => {
      moves.push(url);
      return new Promise(() => undefined);
    },
    on: (ev: string, f: () => void) => void (on.get(ev) ?? on.set(ev, new Set()).get(ev)!).add(f),
    removeListener: (ev: string, f: () => void) => void on.get(ev)?.delete(f),
  } as unknown as TabPage;
  const emit = (ev: string, input?: { type: string }) =>
    [...(on.get(ev) ?? [])].forEach((f) => (f as (e: unknown, i?: unknown) => void)({}, input));
  const calls: [string, Record<string, unknown>][] = [];
  const served: string[] = [];
  const forwarded: string[] = [];
  const notices: unknown[] = [];
  const joined: [number, unknown][] = [];
  const dialled: string[] = [];
  const asked: [number, string, string][] = [];
  const session = { right: true }; // whether the page is in the session an address loads in
  const agentActs = { on: false };
  const scripts: string[] = [];
  const focus = { password: false }; // whether the page's focused field is a password field
  (page as unknown as { executeJavaScript: (c: string) => Promise<boolean> }).executeJavaScript = async (c) => {
    scripts.push(c);
    return focus.password;
  };
  const touched: number[] = [];
  const pictured = { on: 0, off: 0 };
  const inputs: unknown[] = [];
  const byWatch: boolean[] = []; // whether each input the page fires is told apart as a watch's
  Object.assign(page, {
    beginFrameSubscription: () => void pictured.on++,
    endFrameSubscription: () => void pictured.off++,
    capturePage: async () => ({
      isEmpty: () => false,
      getSize: () => ({ width: 800, height: 600 }),
      resize: () => assert.fail('a page in its own units is not scaled'),
      toJPEG: () => Buffer.from('jpg'),
    }),
    sendInputEvent: (e: { type: string }) => {
      inputs.push(e);
      byWatch.push(tabs.watchInput(page));
      emit(e.type.startsWith('key') ? 'before-input-event' : 'before-mouse-event', e);
    },
    insertText: async (text: string) => void inputs.push({ text }),
    debugger: {
      attached: false,
      isAttached() {
        return this.attached;
      },
      attach() {
        this.attached = true;
      },
      detach() {
        this.attached = false;
      },
      on: () => undefined,
      removeListener: () => undefined,
      sendCommand: async (method: string) => (method === 'Runtime.evaluate' ? { result: { value: true } } : {}),
    },
  });
  const remade = { ...page, id: 5 } as TabPage; // the page the window makes in its place
  const tabs = new WebTabs(ORIGIN, {
    page: (id) => (id === 3 ? page : id === 5 ? remade : null),
    endpoints: {
      serve: async () => {
        served.push('serve');
        return 'http://127.0.0.1:4100/tok';
      },
      drop: () => void served.push('drop'),
      acting: () => agentActs.on,
      personActed: (p) => void touched.push(p.id),
      join: (p, ws) => {
        joined.push([p.id, ws]);
        return true;
      },
    },
    call: async (method, params) => void calls.push([method, params]),
    dial: async (id) => {
      dialled.push(id);
      return { close: () => undefined, id } as unknown as WebSocket;
    },
    node: () => 'mini',
    inSession: async (p, url, node) => {
      asked.push([p.id, url, node]);
      return session.right;
    },
    forward: (n) => {
      forwarded.push(n.kind);
      notices.push(n);
    },
    scale: () => 1,
    clip: () => ({ text: '', html: '' }),
  });
  const told = () => calls.map(([m, p]) => [m, p.tab, p.url, p.title, p.endpoint]);
  return {
    tabs,
    s,
    emit,
    calls,
    served,
    forwarded,
    notices,
    joined,
    dialled,
    asked,
    session,
    remade,
    agentActs,
    scripts,
    focus,
    touched,
    pictured,
    inputs,
    byWatch,
    moves,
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
  assert.equal(t.calls.at(-1)?.[1].closed, undefined);
  await t.tabs.show(caller, { tab: 'w2', id: 3 });
  await t.tabs.show(caller, { tab: 'w2', id: null, closed: true });
  assert.equal(t.calls.at(-1)?.[1].closed, true, 'the person closed it: its agent is told');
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
  assert.equal(u.listeners(), 8, "the page events and the person's press and key");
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
  assert.equal(t.calls[0][0], 'webtab.serve');
  assert.deepEqual(t.forwarded, ['webtab_user', 'webtab_user']);
});

test("the person's press or key on a driven page holds it once until they use the app elsewhere; a key marks the password field it lands in, whose page navigating ends the hold too", async () => {
  const t = setup();
  await t.tabs.show(caller, { tab: 'w1', id: 3 });
  const held = () => t.calls.filter(([m]) => m === 'webtab.held').length;
  const given = () => t.calls.filter(([m]) => m === 'webtab.continue').length;
  const tick = () => new Promise((r) => setImmediate(r));
  t.emit('before-input-event', { type: 'keyDown' });
  await tick();
  assert.equal(t.scripts.length, 1, 'a key of the person marks the field it lands in, driven or not');
  assert.equal(held(), 0, 'a page no agent drives is held by nobody');
  t.tabs.notice({ kind: 'webtab_user', tab: 'w1', agent: 'gp.ann' });
  await tick();
  t.agentActs.on = true;
  t.emit('before-mouse-event', { type: 'mouseDown' });
  t.agentActs.on = false;
  t.emit('before-mouse-event', { type: 'mouseMove' });
  assert.deepEqual(t.touched, [3], "the agent's own input and a move are no use of the page");
  assert.equal(held(), 0, "the agent's own press holds nothing");
  const servedBefore = t.served.length;
  t.emit('before-mouse-event', { type: 'mouseDown' });
  t.emit('before-input-event', { type: 'keyDown' });
  await tick();
  assert.deepEqual(t.touched, [3, 3, 3], "the person's press and key make the agent's input wait");
  assert.equal(held(), 1, 'a press holds it, told once');
  assert.equal(t.forwarded.filter((k) => k === 'webtab_person').length, 2, 'the window dims the cursor');
  assert.equal(t.tabs.elsewhere('w1'), false, 'the person here took it');
  assert.deepEqual(t.served.slice(servedBefore), ['drop', 'serve'], 'the agent connection ends');
  t.tabs.outside({ id: 3 });
  assert.equal(given(), 0, "the held page's own input keeps the hold");
  t.tabs.outside(null);
  await tick();
  assert.equal(given(), 1, 'a press in the app window gives the page back');
  assert.deepEqual(t.forwarded.slice(-1), ['webtab_resumed']);
  t.emit('before-mouse-event', { type: 'mouseDown' });
  await tick();
  assert.equal(held(), 2, 'the next press holds again');
  t.emit('did-navigate');
  await tick();
  assert.equal(given(), 1, 'a press hold outlasts the link it followed');
  t.focus.password = true;
  t.emit('before-input-event', { type: 'keyDown' });
  await tick();
  assert.equal(held(), 2, 'a key on the held page holds nothing new');
  t.emit('did-navigate');
  await tick();
  assert.equal(given(), 2, 'with a password field typed into, the page navigating gives it back: the form went');
  assert.equal(t.tabs.elsewhere('w1'), true, 'given back to the agent');
});

test('a refused give-back is told to the window and the hold stays until the next press outside', async () => {
  const t = setup();
  await t.tabs.show(caller, { tab: 'w1', id: 3 });
  t.tabs.notice({ kind: 'webtab_user', tab: 'w1', agent: 'gp.ann' });
  await new Promise((r) => setImmediate(r));
  t.focus.password = true;
  t.emit('before-input-event', { type: 'keyDown' });
  await new Promise((r) => setImmediate(r));
  const tabs = t.tabs as unknown as { d: { call: (m: string, p: unknown) => Promise<unknown> } };
  const ok = tabs.d.call;
  tabs.d.call = async (m, p) => (m === 'webtab.continue' ? Promise.reject(new Error('a field could not be emptied')) : ok(m, p));
  t.tabs.outside(null);
  await new Promise((r) => setImmediate(r));
  assert.deepEqual(t.forwarded.slice(-1), ['webtab_resume_failed']);
  tabs.d.call = ok;
  t.tabs.outside(null);
  await new Promise((r) => setImmediate(r));
  assert.deepEqual(t.forwarded.slice(-1), ['webtab_resumed']);
});

test("a watch's hold is not ended by the app window's own input", async () => {
  const t = setup();
  await t.tabs.show(caller, { tab: 'w1', id: 3 });
  t.tabs.notice({ kind: 'webtab_user', tab: 'w1', agent: 'gp.ann' });
  t.tabs.notice({ kind: 'webtab_holder', tab: 'w1', name: 'Ann' });
  t.tabs.outside(null);
  await new Promise((r) => setImmediate(r));
  assert.equal(t.calls.filter(([m]) => m === 'webtab.continue').length, 0);
});

test("the app window's press or key, or its losing focus, counts as going elsewhere", () => {
  const on = new Map<string, (e: unknown, i: { type: string }) => void>();
  const host = { on: (ev: string, f: never) => void on.set(ev, f), removeListener: (ev: string) => void on.delete(ev) };
  let n = 0;
  const win = { on: (ev: string, f: never) => void on.set(ev, f), removeListener: (ev: string) => void on.delete(ev) };
  const off = followHost(host, win, () => n++);
  assert.deepEqual([...on.keys()].sort(), ['before-input-event', 'before-mouse-event', 'blur']);
  on.get('before-mouse-event')!({}, { type: 'mouseMove' });
  on.get('before-mouse-event')!({}, { type: 'mouseDown' });
  on.get('before-input-event')!({}, { type: 'keyUp' });
  on.get('before-input-event')!({}, { type: 'keyDown' });
  assert.equal(n, 2);
  on.get('blur')!({}, { type: '' });
  assert.equal(n, 3);
  off();
  assert.equal(on.size, 0);
});

test('the app window is heard only from itself', () => {
  const t = setup();
  const other = { senderFrame: { url: 'https://evil.example/', parent: null }, sender: host };
  assert.equal(t.tabs.ready(other).ok, false);
  assert.deepEqual(t.calls, []);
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

test("a watched tab is pictured until the watch ends; a watch's take pauses it as a click does, and its holder's input holds nothing new", async () => {
  const t = setup();
  const tick = () => new Promise((r) => setImmediate(r));
  await t.tabs.show(caller, { tab: 'w1', id: 3 });
  t.tabs.notice({ kind: 'webtab_user', tab: 'w1', agent: 'gp.ann' });
  t.tabs.notice({ kind: 'webtab_watch', tab: 'w1', on: true });
  await tick();
  const frames = t.calls.filter(([m]) => m === 'webtab.frame');
  assert.deepEqual(
    frames.map(([, p]) => [p.tab, p.data, p.width, p.height]),
    [['w1', Buffer.from('jpg').toString('base64'), 800, 600]],
  );
  // Passkey notes are off by the founder's choice (web-watch.ts); restore these asserts when they are turned back on.
  // assert.deepEqual(t.calls.filter(([m]) => m === 'webtab.passkey').map(([, p]) => [p.tab, p.pending]), [['w1', true]]);
  t.tabs.notice({ kind: 'webtab_watch', tab: 'w1', on: false });
  assert.deepEqual(t.pictured, { on: 1, off: 1 });
  // assert.deepEqual(t.calls.filter(([m]) => m === 'webtab.passkey').map(([, p]) => p.pending), [true, false]);

  const n = t.served.length;
  t.tabs.notice({ kind: 'webtab_holder', tab: 'w1', name: 'Ron' });
  await tick();
  assert.deepEqual(t.served.slice(n), ['drop', 'serve'], "the agent's connection ends, as on the person's own click");
  t.tabs.notice({ kind: 'webtab_holder', tab: 'w1', name: 'Ron' });
  await tick();
  assert.equal(t.served.length, n + 2, 'once');
  assert.equal(t.tabs.elsewhere('w1'), true, 'a watch holds it: a right-click here opens no menu');
  t.tabs.notice({ kind: 'webtab_input', tab: 'w1', event: { kind: 'mouse', action: 'down', x: 5.4, y: 6, button: 'left', clicks: 1 } });
  t.tabs.notice({ kind: 'webtab_input', tab: 'w1', event: { kind: 'text', text: 'pw' } });
  t.tabs.notice({ kind: 'webtab_holder', tab: 'w1', name: null });
  t.tabs.notice({ kind: 'webtab_input', tab: 'w1', event: { kind: 'key', action: 'down', key: 'a', code: 'KeyA', text: 'a' } });
  await tick();
  await tick();
  assert.deepEqual(t.inputs.slice(0, 2), [
    { type: 'mouseDown', x: 5, y: 6, button: 'left', clickCount: 1, modifiers: ['leftbuttondown'] },
    { text: 'pw' },
  ]);
  assert.equal(t.calls.filter(([m]) => m === 'webtab.held').length, 0, 'the watch holder is held already');
  assert.ok(t.byWatch.length > 0 && t.byWatch.every(Boolean), "a watch's input is told apart, so the page's menu and keys skip it");
  assert.equal(t.tabs.watchInput({ id: 3 }), false, 'and only while it is sent');
  assert.equal(t.scripts.length, 2, 'the pasted text and the key mark the password field they land in');
  assert.ok(!t.forwarded.includes('webtab_watch') && !t.forwarded.includes('webtab_input'), 'the window is not told');
  assert.equal(t.forwarded.filter((k) => k === 'webtab_holder').length, 3, 'who holds it is shown in the window');
});

test("a watch's drag carries its pressed button, and its shortcuts run the page's own editing commands, never a paste of this machine", async () => {
  const t = setup();
  const tick = () => new Promise((r) => setImmediate(r));
  await t.tabs.show(caller, { tab: 'w1', id: 3 });
  const edits: string[] = [];
  for (const c of ['selectAll', 'copy', 'cut', 'paste', 'undo', 'redo'])
    Object.assign(t.tabs['tabs'].get('w1')!.page, { [c]: () => void edits.push(c) });
  const input = (event: object) => t.tabs.notice({ kind: 'webtab_input', tab: 'w1', event } as never);
  input({ kind: 'mouse', action: 'down', x: 1, y: 1, button: 'left', clicks: 1 });
  input({ kind: 'mouse', action: 'move', x: 9, y: 1 });
  input({ kind: 'mouse', action: 'up', x: 9, y: 1, button: 'left', clicks: 1 });
  input({ kind: 'mouse', action: 'move', x: 12, y: 1 });
  const meta = process.platform === 'darwin' ? 4 : 2;
  for (const key of ['a', 'c', 'v', 'z']) input({ kind: 'key', action: 'down', key, code: `Key${key.toUpperCase()}`, modifiers: meta });
  input({ kind: 'key', action: 'down', key: 'z', code: 'KeyZ', modifiers: meta | 8 });
  for (let i = 0; i < 12; i++) await tick();
  const moves = (t.inputs as { type: string; modifiers?: string[] }[]).filter((e) => e.type === 'mouseMove');
  assert.deepEqual(
    moves.map((m) => m.modifiers),
    [['leftbuttondown'], []],
  );
  assert.deepEqual(edits, ['selectAll', 'copy', 'undo', 'redo']);
});

test("a bar's move from a watch moves the tab's page, one that cannot be made does nothing, and no load holds the next", async () => {
  const t = setup();
  await t.tabs.show(caller, { tab: 'w1', id: 3 });
  const nav = (go: string, url?: string) => t.tabs.notice({ kind: 'webtab_input', tab: 'w1', event: { kind: 'nav', go, url } } as never);
  for (const go of ['back', 'forward', 'reload']) nav(go);
  nav('open', 'https://example.com/a');
  nav('open', 'file:///etc/hosts');
  nav('stop');
  for (let i = 0; i < 12; i++) await new Promise((r) => setImmediate(r));
  assert.deepEqual(t.moves, ['reload', 'https://example.com/a', 'stop']);
  t.s.back = t.s.forward = true;
  nav('back');
  nav('forward');
  for (let i = 0; i < 12; i++) await new Promise((r) => setImmediate(r));
  assert.deepEqual(t.moves.slice(3), ['back', 'forward']);
});

test('a tab tells what its bar shows, again when its page starts and stops loading', async () => {
  const t = setup();
  await t.tabs.show(caller, { tab: 'w1', id: 3 });
  t.s.loading = t.s.back = true;
  t.emit('did-start-loading');
  t.s.loading = false;
  t.s.forward = true;
  t.emit('did-stop-loading');
  assert.deepEqual(
    t.calls.map(([, p]) => [p.can_back, p.can_forward, p.loading]),
    [
      [false, false, false],
      [true, false, true],
      [true, true, false],
    ],
  );
});

test("a dial from the master gives the tab's page the socket dialled back, and is not passed to the window", async () => {
  const t = setup();
  await t.tabs.show(caller, { tab: 'w1', id: 3 });
  t.tabs.notice({ kind: 'webtab_dial', tab: 'w1', dial: 'd1' });
  t.tabs.notice({ kind: 'webtab_dial', tab: 'nope', dial: 'd2' });
  await new Promise((r) => setImmediate(r));
  assert.deepEqual(t.dialled, ['d1'], 'only a tab this app told is dialled for');
  assert.equal(t.joined.length, 1);
  assert.equal(t.joined[0][0], 3);
  assert.ok(!t.forwarded.includes('webtab_dial'));
});

test("an agent's ask goes to the window with the node of the master that asked", () => {
  const t = setup();
  t.tabs.notice({ kind: 'webtab_open', open: 'o1', agent: 'bob', url: 'http://localhost:3000/' });
  assert.deepEqual(t.notices, [{ kind: 'webtab_open', open: 'o1', agent: 'bob', url: 'http://localhost:3000/', node: 'mini' }]);
});

test("an ask for an agent on a runner keeps that runner's node: its localhost is there", () => {
  const t = setup();
  t.tabs.notice({ kind: 'webtab_open', open: 'o1', agent: 'bob', url: 'http://localhost:3000/', node: 'air' });
  assert.deepEqual(t.notices, [{ kind: 'webtab_open', open: 'o1', agent: 'bob', url: 'http://localhost:3000/', node: 'air' }]);
});

test("the person's press or key is told with the serve at most every 30 seconds, the latest one once the time is up", (ctx) => {
  ctx.mock.timers.enable({ apis: ['Date', 'setTimeout'], now: 1_000_000 });
  const t = setup();
  t.tabs.ready(caller);
  const serves = () => t.calls.filter(([m]) => m === 'webtab.serve').map(([, p]) => p.used);
  assert.deepEqual(serves(), [undefined], 'not used yet');
  t.tabs.used();
  assert.deepEqual(serves(), [undefined, 1_000_000]);
  ctx.mock.timers.tick(5_000);
  t.tabs.used();
  ctx.mock.timers.tick(10_000);
  t.tabs.used();
  assert.equal(serves().length, 2, 'held within 30 s');
  ctx.mock.timers.tick(USED_MS - 15_000);
  assert.deepEqual(serves(), [undefined, 1_000_000, 1_015_000]);
});

test("a press in the tab's page counts as use", async () => {
  const t = setup();
  t.tabs.ready(caller);
  await t.tabs.show(caller, { tab: 'w1', id: 3 });
  const used = () => t.calls.filter(([m, p]) => m === 'webtab.serve' && p.used).length;
  t.emit('before-mouse-event', { type: 'mouseDown' });
  assert.equal(used(), 1);
});

test('a tab opened with Open here takes the agent’s page once it is told, and a refusal is told to the window', async () => {
  const t = setup();
  await t.tabs.show(caller, { tab: 'w1', id: 3, here: 'gp.ann' });
  await new Promise((r) => setImmediate(r));
  assert.deepEqual(
    t.calls.map(([m, p]) => [m, p.agent ?? null]),
    [
      ['webtab.set', null],
      ['webtab.here', 'gp.ann'],
    ],
  );
  t.emit('page-title-updated');
  await new Promise((r) => setImmediate(r));
  assert.equal(t.calls.filter(([m]) => m === 'webtab.here').length, 1, 'given once');
  const u = setup();
  const tabs = u.tabs as unknown as { d: { call: (m: string, p: unknown) => Promise<unknown> } };
  const ok = tabs.d.call;
  tabs.d.call = async (m, p) => (m === 'webtab.here' ? Promise.reject(new Error('relay refused')) : ok(m, p));
  await u.tabs.show(caller, { tab: 'w1', id: 3, here: 'gp.ann' });
  await new Promise((r) => setImmediate(r));
  assert.deepEqual(u.notices.slice(-1), [{ kind: 'webtab_here_failed', tab: 'w1', message: 'relay refused' }]);
});

const tick = () => new Promise((r) => setImmediate(r));
const go = (open: string, node?: string) =>
  ({ kind: 'webtab_go', open, tab: 'w1', url: 'http://localhost:8731/', ...(node ? { node } : {}) }) as const;

test('an agent goes to an address: its page stays where that loads in its session, else the window makes it anew and the tab keeps its agent', async () => {
  const t = setup();
  await t.tabs.show(caller, { tab: 'w1', id: 3 });
  t.tabs.notice({ kind: 'webtab_user', tab: 'w1', agent: 'gp.ann' });
  await tick();
  t.calls.length = 0;
  t.forwarded.length = 0;
  t.tabs.notice(go('o1'));
  await tick();
  assert.deepEqual(t.asked, [[3, 'http://localhost:8731/', 'mini']], "an agent of the master's: its node");
  assert.deepEqual(
    t.calls.map(([m, p]) => [m, p.open]),
    [['webtab.set', 'o1']],
  );
  assert.deepEqual(t.forwarded, [], 'the window makes nothing');

  t.session.right = false;
  t.calls.length = 0;
  t.tabs.notice(go('o2', 'air'));
  await tick();
  assert.deepEqual(t.notices.at(-1), go('o2', 'air'));
  await t.tabs.astray({ id: 3 }, 'http://localhost:8731/');
  assert.equal(t.asked.at(-1)?.[2], 'air', 'the agent moved to another machine since it was given the tab');
  t.emit('destroyed'); // the old page goes, then the window says so, then the new one shows
  await t.tabs.show(caller, { tab: 'w1', id: null });
  assert.equal(t.calls.length, 0, 'the daemon keeps the tab meanwhile');
  await t.tabs.show(caller, { tab: 'w1', id: 5 });
  assert.deepEqual(
    t.calls.map(([m, p]) => [m, p.open]),
    [['webtab.set', 'o2']],
  );
  assert.equal(t.tabs.elsewhere('w1'), true, 'the agent drives it still');
  t.emit('destroyed');
  assert.equal(t.calls.at(-1)?.[0], 'webtab.drop', 'a page that goes later takes its tab');
});

test('a tab whose page was never made anew goes: closed by the person, let go of, or asked for again', async () => {
  const ends = {
    closed: (t: ReturnType<typeof setup>) => t.tabs.show(caller, { tab: 'w1', id: null, closed: true }),
    'let go of': (t: ReturnType<typeof setup>) => t.tabs.notice({ kind: 'webtab_user', tab: 'w1', agent: null }),
    'asked for again': (t: ReturnType<typeof setup>) => t.tabs.notice(go('o2')),
  };
  for (const [how, end] of Object.entries(ends)) {
    const t = setup();
    await t.tabs.show(caller, { tab: 'w1', id: 3 });
    t.tabs.notice({ kind: 'webtab_user', tab: 'w1', agent: 'gp.ann' });
    t.session.right = false;
    t.tabs.notice(go('o1'));
    await tick();
    await t.tabs.show(caller, { tab: 'w1', id: null });
    t.calls.length = 0;
    await end(t);
    const drops = t.calls.filter(([m]) => m === 'webtab.drop').map(([, p]) => !!p.closed);
    assert.deepEqual(drops, [how === 'closed'], how);
  }
});

test('a page the person just took is not made anew under them', async () => {
  const t = setup();
  await t.tabs.show(caller, { tab: 'w1', id: 3 });
  t.tabs.notice({ kind: 'webtab_user', tab: 'w1', agent: 'gp.ann' });
  t.tabs.notice({ kind: 'webtab_holder', tab: 'w1', name: 'Ann' });
  await tick();
  t.session.right = false;
  t.forwarded.length = 0;
  t.tabs.notice(go('o1'));
  await tick();
  assert.deepEqual(t.forwarded, []);
});

test("a loopback address is refused in a page outside its agent's machine's session, and only there", async () => {
  const t = setup();
  await t.tabs.show(caller, { tab: 'w1', id: 3 });
  t.session.right = false;
  assert.equal(await t.tabs.astray({ id: 3 }, 'http://localhost:8731/'), null, 'no agent drives it');
  t.tabs.notice({ kind: 'webtab_user', tab: 'w1', agent: 'gp.ann', node: 'air' });
  await tick();
  assert.match(
    (await t.tabs.astray({ id: 3 }, 'http://localhost:8731/')) ?? '',
    /localhost:8731 in this page is not on the machine you run on/,
  );
  assert.deepEqual(t.asked.at(-1), [3, 'http://localhost:8731/', 'air']);
  assert.equal(await t.tabs.astray({ id: 3 }, 'https://example.com/'), null);
  t.session.right = true;
  assert.equal(await t.tabs.astray({ id: 3 }, 'http://127.0.0.1:8731/'), null);
});
