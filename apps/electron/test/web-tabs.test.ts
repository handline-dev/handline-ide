import { test } from 'node:test';
import assert from 'node:assert/strict';
import { focusActs } from '#src/web-act-focus.ts';
import { followFocus, followHost } from '#src/web-hold.ts';
import { USED_MS } from '#src/web-tabs.ts';
import { caller, host, ORIGIN, setup } from '#test/web-tabs.ts';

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
  assert.deepEqual(u.served, ['serve']);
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
  assert.deepEqual(t.tabs.user('w1'), { agent: 'gp.ann', node: 'mini' }, "an agent with no node runs on the master's");
  t.tabs.notice({ kind: 'webtab_user', tab: 'w1', agent: 'gp.bo', node: 'air' });
  assert.deepEqual([t.tabs.user('w1'), t.tabs.user('w2')], [{ agent: 'gp.bo', node: 'air' }, undefined]);
  t.tabs.notice({ kind: 'webtab_user', tab: 'w1', agent: null });
  assert.equal(t.tabs.user('w1'), undefined, 'a tab no agent drives has none');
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
  t.emit('before-input-event', { type: 'keyDown' });
  await tick();
  assert.equal(t.forwarded.filter((k) => k === 'webtab_password').length, 1, 'the window is told once that the person typed a password');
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

test('a page an agent acts on takes its blur as the person uses the window or another tab, and not by what the agent does there', async () => {
  const t = setup();
  await t.tabs.show(caller, { tab: 'w1', id: 3 });
  const said: boolean[] = [];
  const sendCommand = async (_m: string, p?: object) => void said.push((p as { enabled: boolean }).enabled);
  const acts = focusActs({ id: 4, isDestroyed: () => false, debugger: { sendCommand } }, { held: () => true });
  await acts.run('input', async () => undefined);
  t.agentActs.on = true;
  t.emit('before-mouse-event', { type: 'mouseDown' });
  assert.deepEqual(said, [true]);
  t.agentActs.on = false;
  t.emit('before-mouse-event', { type: 'mouseDown' });
  assert.deepEqual(said, [true, false]);
  await acts.run('input', async () => undefined);
  t.tabs.windowUsed('press');
  assert.deepEqual(said, [true, false, true, false]);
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

test('letters composed in a page, which fire no key there, are the person’s as a key is: the agent waits and the tab is held', async () => {
  const t = setup();
  await t.tabs.show(caller, { tab: 'w1', id: 3 });
  t.tabs.notice({ kind: 'webtab_user', tab: 'w1', agent: 'gp.ann' });
  t.tabs.composed({ id: 4 });
  assert.deepEqual(t.touched, [], 'another page');
  t.agentActs.on = true; // its own input is still on its way
  t.tabs.composed({ id: 3 });
  assert.deepEqual(t.touched, [3]);
  assert.equal(t.forwarded.filter((k) => k === 'webtab_held').length, 1);
});

test("a watch's press in a page an agent drives is told to the window as a person's", async () => {
  const t = setup();
  const tick = () => new Promise((r) => setImmediate(r));
  await t.tabs.show(caller, { tab: 'w1', id: 3 });
  t.tabs.notice({ kind: 'webtab_user', tab: 'w1', agent: 'gp.ann' });
  t.tabs.notice({ kind: 'webtab_holder', tab: 'w1', name: 'Ann' });
  await tick();
  t.tabs.notice({ kind: 'webtab_input', tab: 'w1', event: { kind: 'mouse', action: 'down', x: 5, y: 6, button: 'left', clicks: 1 } });
  await tick();
  assert.equal(t.forwarded.filter((k) => k === 'webtab_person').length, 1);
});

test('the app window is told as it gains and loses the focus, and what it has now when asked', () => {
  const on = new Map<string, () => void>();
  const said: boolean[] = [];
  let focused = true;
  const win = { isFocused: () => focused, on: (ev: string, f: () => void) => void on.set(ev, f) };
  const now = followFocus(win, (s) => said.push(s.focused));
  assert.deepEqual(said, []);
  now();
  focused = false;
  now();
  on.get('focus')!();
  on.get('blur')!();
  assert.deepEqual(said, [true, false, true, false]);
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

test('the first set after a drop names the agent the app last heard of, until the daemon answers it', async () => {
  const t = setup();
  const tick = () => new Promise((r) => setImmediate(r));
  await t.tabs.show(caller, { tab: 'w1', id: 3 });
  t.tabs.notice({ kind: 'webtab_user', tab: 'w1', agent: 'gp.ann' });
  await tick();
  const sets = () => t.calls.filter(([m]) => m === 'webtab.set').map(([, p]) => p.user);
  const n = sets().length;
  t.tabs.forget(); // its page is served anew, and the set of that waits for the connection to open
  await tick();
  t.tabs.tellAll();
  await tick();
  assert.deepEqual(sets().slice(n), ['gp.ann', undefined]);
});

test("a hold the window lost is told again when it loads anew, and one the daemon's drop ended is told ended", async () => {
  const t = setup();
  const tick = () => new Promise((r) => setImmediate(r));
  await t.tabs.show(caller, { tab: 'w1', id: 3 });
  t.tabs.notice({ kind: 'webtab_user', tab: 'w1', agent: 'gp.ann' });
  await tick();
  t.emit('before-mouse-event', { type: 'mouseDown' });
  t.focus.password = true;
  t.emit('before-input-event', { type: 'keyDown' });
  await tick();
  const n = t.forwarded.length;
  t.tabs.ready(caller);
  assert.deepEqual(t.forwarded.slice(n), ['webtab_held', 'webtab_password']);
  t.tabs.forget();
  assert.deepEqual(t.forwarded.slice(-1), ['webtab_resumed']);
  const m = t.forwarded.length;
  t.tabs.ready(caller);
  assert.deepEqual(t.forwarded.slice(m), [], 'no hold is left to tell');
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

test("a watched page acts focused only from its holder's input, and takes its blur as the person here presses elsewhere", async () => {
  const t = setup();
  const tick = () => new Promise((r) => setTimeout(r, 5));
  await t.tabs.show(caller, { tab: 'w1', id: 3 });
  const { debugger: d } = t.tabs['tabs'].get('w1')!.page;
  const said: unknown[] = [];
  const send = d.sendCommand;
  d.sendCommand = async (method, params) => {
    if (method !== 'Emulation.setFocusEmulationEnabled') return send(method, params);
    said.push((params as { enabled: boolean }).enabled);
  };
  t.tabs.notice({ kind: 'webtab_user', tab: 'w1', agent: 'gp.ann' });
  t.tabs.notice({ kind: 'webtab_watch', tab: 'w1', on: true });
  await tick();
  assert.deepEqual(said, [], 'a watch alone leaves the page its own focus');
  t.tabs.notice({ kind: 'webtab_input', tab: 'w1', event: { kind: 'mouse', action: 'down', x: 5, y: 6, button: 'left', clicks: 1 } });
  await tick();
  assert.deepEqual(said, [true]);
  t.tabs.windowUsed('press');
  assert.deepEqual(said, [true, false]);
  t.tabs.notice({ kind: 'webtab_watch', tab: 'w1', on: false });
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

test("a new-tab link an agent pressed loads in its own page, shown or not; a person's goes to the window, for a new tab", async () => {
  const t = setup();
  const tick = () => new Promise((r) => setImmediate(r));
  await t.tabs.show(caller, { tab: 'w1', id: 3 });
  t.tabs.link('w1', 'https://example.com/a');
  assert.deepEqual(t.notices, [{ kind: 'webtab_open_link', tab: 'w1', url: 'https://example.com/a' }], 'a tab no agent drives');
  t.tabs.notice({ kind: 'webtab_user', tab: 'w1', agent: 'gp.ann' });
  await tick();
  const told = t.notices.length;
  t.tabs.link('w1', 'http://localhost:8731/');
  assert.deepEqual([t.moves, t.notices.length], [['http://localhost:8731/'], told], 'the agent has one page');
  t.emit('before-mouse-event', { type: 'mouseDown' });
  await tick();
  t.tabs.link('w1', 'https://example.com/b');
  assert.deepEqual(t.notices.slice(-1), [{ kind: 'webtab_open_link', tab: 'w1', url: 'https://example.com/b' }], 'the person took it');
  assert.equal(t.moves.length, 1);
});

test("a device's hold with a view lays the tab out at it, and its end lets go", async () => {
  const t = setup();
  await t.tabs.show(caller, { tab: 'w1', id: 3 });
  const view = { width: 393, height: 852, touch: true };
  t.tabs.notice({ kind: 'webtab_holder', tab: 'w1', name: 'Sam', view });
  t.tabs.notice({ kind: 'webtab_holder', tab: 'w1', name: null });
  t.tabs.notice({ kind: 'webtab_holder', tab: 'w1', name: 'Ann' });
  assert.deepEqual(t.views, [
    ['w1', view, 'hold'],
    ['w1', null, 'hold'],
    ['w1', null, 'hold'],
  ]);
});

test('a page opened at a phone view is laid out at it once its tab shows', async () => {
  const t = setup();
  const view = { width: 393, height: 852, touch: true };
  t.tabs.notice({ kind: 'webtab_open', open: 'o1', agent: 'gp.ann', url: 'https://example.com/', view });
  assert.deepEqual(t.views, []);
  await t.tabs.show(caller, { tab: 'w1', id: 3, open: 'o1' });
  assert.deepEqual(t.views, [['w1', view, 'open']]);
});
