import { test } from 'node:test';
import assert from 'node:assert/strict';
import { EventEmitter } from 'node:events';
import fs from 'node:fs';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import { WebSocket } from 'ws';
import { DebugLeases } from '#src/debug-lease.ts';
import { OWN_DIALOGS, PageEndpoints, type EndpointPage } from '#src/web-endpoint.ts';
import { fakeFrames, payFrame } from '#test/fake-frames.ts';

/** A web tab's page: its debugger answers every command with its name, and keeps what was asked of it. `asFocused`: each word that it acts as if it had the focus. */
function fakePage(id = 7) {
  const s = { attached: false, attaches: 0, detaches: 0, reloads: 0, destroyed: false, othersDebugger: false };
  const sent: string[] = [];
  const input: unknown[] = [];
  const asFocused: boolean[] = [];
  const ran: string[] = [];
  const scripts = new Map<string, unknown>(); // what a new document gets
  let added = 0;
  const frame = { processId: 1, parent: null, executeJavaScript: async (code: string) => void ran.push(code) };
  const on = new Map<string, Set<(...a: never[]) => void>>();
  const listen = (ev: string, f: (...a: never[]) => void) => void (on.get(ev) ?? on.set(ev, new Set()).get(ev)!).add(f);
  const emit = (ev: string, ...a: unknown[]) => [...(on.get(ev) ?? [])].forEach((f) => (f as (...x: unknown[]) => void)(...a));
  const frames = fakeFrames();
  const page = {
    id,
    isDestroyed: () => s.destroyed,
    mainFrame: { framesInSubtree: [frame, frame] },
    sendInputEvent: (e: unknown) => void input.push(e),
    insertText: async (text: string) => void input.push({ text }),
    getURL: () => 'https://example.com/',
    getTitle: () => 'Example',
    reload: () => void s.reloads++,
    reloadIgnoringCache: () => void s.reloads++,
    on: listen,
    removeListener: (ev: string, f: (...a: never[]) => void) => void on.get(ev)?.delete(f),
    debugger: {
      isAttached: () => s.attached,
      attach() {
        if (s.othersDebugger) throw new Error('Another debugger is already attached');
        s.attached = true;
        s.attaches++;
      },
      detach() {
        s.attached = false;
        s.detaches++;
      },
      async sendCommand(method: string, params?: object) {
        if (!s.attached) throw new Error('not attached');
        if (method === 'Emulation.setFocusEmulationEnabled') return void asFocused.push((params as { enabled: boolean }).enabled);
        if (method === 'Runtime.evaluate' ? 'contextId' in (params ?? {}) : /^Page\.(getFrameTree|createIso)/.test(method))
          return frames.send(method, params);
        sent.push(method);
        const { source, identifier } = (params ?? {}) as { source?: unknown; identifier?: string };
        if (method === 'Page.addScriptToEvaluateOnNewDocument') {
          scripts.set(String(++added), source);
          return { identifier: String(added) };
        }
        if (method === 'Page.removeScriptToEvaluateOnNewDocument') scripts.delete(identifier ?? '');
        if (method.startsWith('Input.')) input.push(params);
        return { did: method };
      },
      on: listen,
      removeListener: (ev: string, f: (...a: never[]) => void) => void on.get(ev)?.delete(f),
    },
  } as unknown as EndpointPage;
  const listeners = (ev: string) => on.get(ev)?.size ?? 0;
  return { page, s, sent, input, asFocused, ran, scripts, emit, listeners };
}

function get(url: string, headers: Record<string, string> = {}): Promise<{ status: number; body: unknown }> {
  return new Promise((resolve, reject) => {
    http
      .get(url, { headers }, (res) => {
        let b = '';
        res.on('data', (c) => (b += c));
        res.on('end', () => resolve({ status: res.statusCode ?? 0, body: JSON.parse(b) }));
      })
      .on('error', reject);
  });
}

/** A DevTools connection: send a command, get its answer. */
async function connect(url: string, headers: Record<string, string> = {}) {
  const ws = new WebSocket(url, { headers });
  const events: { method: string }[] = [];
  const answers = new Map<number, (m: unknown) => void>();
  ws.on('message', (d) => {
    const m = JSON.parse(d.toString()) as { id?: number; method?: string };
    if (m.id !== undefined) answers.get(m.id)?.(m);
    else events.push(m as { method: string });
  });
  await new Promise((resolve, reject) => {
    ws.once('open', resolve);
    ws.once('error', reject);
  });
  let n = 0;
  const call = (method: string, params: object = {}) =>
    new Promise<{ result?: unknown; error?: { message: string } }>((resolve) => {
      answers.set(++n, resolve as (m: unknown) => void);
      ws.send(JSON.stringify({ id: n, method, params }));
    });
  const closed = new Promise((resolve) => ws.once('close', resolve));
  return { ws, call, events, closed };
}

async function served() {
  const leases = new DebugLeases();
  const endpoints = new PageEndpoints({ leases });
  const f = fakePage();
  const base = await endpoints.serve(f.page);
  const list = (await get(`${base}/json/list`)).body as { id: string; type: string; url: string; webSocketDebuggerUrl: string }[];
  return { endpoints, leases, f, base, list, ws: list[0].webSocketDebuggerUrl };
}

test('each page has its own random token: its /json/list shows that one page; a wrong or another token finds nothing', async (t) => {
  const { endpoints, f, base, list } = await served();
  t.after(() => endpoints.stop());
  const other = fakePage(8);
  const otherBase = await endpoints.serve(other.page);
  assert.match(base, /^http:\/\/127\.0\.0\.1:\d+\/[0-9a-f]{64}$/);
  assert.notEqual(base, otherBase);
  assert.equal(await endpoints.serve(f.page), base, 'the same token while the page is served');
  assert.deepEqual(list, [
    {
      id: 'page-7',
      type: 'page',
      title: 'Example',
      url: 'https://example.com/',
      webSocketDebuggerUrl: `${base.replace('http', 'ws')}/devtools/page/page-7`,
    },
  ]);
  const port = new URL(base).port;
  assert.equal((await get(`http://127.0.0.1:${port}/json/list`)).status, 404);
  assert.equal((await get(`http://127.0.0.1:${port}/${'0'.repeat(64)}/json/list`)).status, 404);
  assert.equal((await get(`${base}/json/new?about:blank`)).status, 404);
  endpoints.drop(f.page);
  assert.equal((await get(`${base}/json/list`)).status, 404, 'a dropped page answers no more');
});

test('a request with an Origin, or with a Host that is not loopback, is refused, over http and websocket', async (t) => {
  const { endpoints, f, base, ws } = await served();
  t.after(() => endpoints.stop());
  const port = new URL(base).port;
  assert.equal((await get(`${base}/json/list`, { Origin: 'https://evil.example' })).status, 403);
  assert.equal((await get(`${base}/json/list`, { Host: `evil.example:${port}` })).status, 403);
  assert.equal((await get(`${base}/json/list`, { Host: `localhost:${port}` })).status, 200);
  await assert.rejects(connect(ws, { Origin: 'https://evil.example' }), /403/);
  await assert.rejects(connect(ws, { Host: `evil.example:${port}` }), /403/);
  await assert.rejects(connect(ws.replace('page-7', 'page-8')), /403/);
  assert.equal(f.s.attaches, 0, 'a refused connection never touched the page');
});

test('the page is driven over its websocket; what reaches past it is refused and never sent', async (t) => {
  const { endpoints, f, ws } = await served();
  t.after(() => endpoints.stop());
  const c = await connect(ws);
  assert.deepEqual((await c.call('Runtime.evaluate', { expression: '1' })).result, { did: 'Runtime.evaluate' });
  for (const m of [
    'Browser.close',
    'Target.createTarget',
    'Storage.getCookies',
    'Network.getAllCookies',
    'Network.getCookies',
    'IndexedDB.requestDatabaseNames',
    'DOMStorage.getDOMStorageItems',
    'Page.close',
    'Input.imeSetComposition',
    'Page.getCookies',
    'Page.deleteCookie',
    'Network.setRequestInterception',
    'Network.enableDeviceBoundSessions',
    'Network.deleteDeviceBoundSession',
    'Page.setInterceptFileChooserDialog',
    'Page.handleFileChooser',
    'Page.addScriptToEvaluateOnLoad',
    'DOM.getFileInfo',
  ])
    assert.match((await c.call(m)).error?.message ?? '', /reaches past this page/, m);
  assert.match((await c.call('Page.navigate', { url: 'file:///etc/passwd' })).error?.message ?? '', /http\(s\) addresses only/);
  assert.match((await c.call('DOM.setFileInputFiles', { files: ['/etc/passwd'] })).error?.message ?? '', /takes no files/);
  assert.equal((await c.call('DOM.setFileInputFiles', { files: [] })).error, undefined, 'emptying an input names no file');
  assert.match(
    (await c.call('Page.createIsolatedWorld', { frameId: 'F', grantUniveralAccess: true })).error?.message ?? '',
    /universal access/,
  );
  assert.deepEqual((await c.call('Page.navigate', { url: 'https://example.org/' })).result, { did: 'Page.navigate' });
  assert.deepEqual(f.sent, ['Runtime.evaluate', 'DOM.setFileInputFiles', 'Page.navigate']);
  const answer = new Promise((resolve) => c.ws.on('message', (d) => resolve(JSON.parse(d.toString()))));
  c.ws.send(JSON.stringify({ id: 99, method: 'Runtime.evaluate', params: {}, sessionId: 'S1' }));
  assert.match(JSON.stringify(await answer), /the page only/);
  f.emit('message', {}, 'Page.loadEventFired', { timestamp: 1 }, '');
  f.emit('message', {}, 'DOM.setChildNodes', {}, 'S9');
  f.emit('message', {}, 'Network.responseReceivedExtraInfo', { headers: { 'set-cookie': 'sid=1' } }, '');
  await new Promise((r) => setTimeout(r, 50));
  assert.deepEqual(
    c.events.map((e) => e.method),
    ['Page.loadEventFired'],
    "only the page's own events, not another session's, nor the raw cookie headers",
  );
  c.ws.close();
});

test('a reload is the page’s own, and keys and text too, as a key the page knows', async (t) => {
  const { endpoints, f, ws } = await served();
  t.after(() => endpoints.stop());
  const c = await connect(ws);
  await c.call('Page.reload');
  assert.equal(f.s.reloads, 1);
  await c.call('Input.insertText', { text: 'hi' });
  await c.call('Input.dispatchKeyEvent', { type: 'keyDown', key: 'Enter', text: '\r', modifiers: 0 });
  await c.call('Input.dispatchKeyEvent', { type: 'rawKeyDown', key: 'ArrowLeft', modifiers: 8 });
  await c.call('Input.dispatchKeyEvent', { type: 'rawKeyDown', key: 'Backspace', modifiers: 0 });
  await c.call('Input.dispatchKeyEvent', { type: 'rawKeyDown', key: 'a', modifiers: 4, commands: ['selectAll'] });
  assert.deepEqual(f.input, [
    { text: 'hi' },
    { type: 'keyDown', keyCode: 'Enter', modifiers: [] },
    { type: 'char', keyCode: 'Enter', modifiers: [] },
    { type: 'keyDown', keyCode: 'Left', modifiers: ['shift'] },
    { type: 'keyDown', keyCode: 'Backspace', modifiers: [] },
  ]);
  c.ws.close();
});

test('the agent’s press is marked as the agent’s until the page fires its event; a move goes over DevTools as sent', async (t) => {
  const { endpoints, f, ws } = await served();
  t.after(() => endpoints.stop());
  const c = await connect(ws);
  await c.call('Input.dispatchMouseEvent', { type: 'mousePressed', x: 10.4, y: 20, button: 'left', clickCount: 1, modifiers: 4 });
  assert.deepEqual(f.input, [{ type: 'mousePressed', x: 10, y: 20, modifiers: 4, buttons: 1, button: 'left', clickCount: 1 }]);
  assert.equal(endpoints.acting(f.page), true, 'marked while the page has not fired its event');
  let read: boolean | null = null;
  f.page.on('input-event', () => (read = endpoints.acting(f.page)));
  f.emit('input-event', {}, { type: 'mouseDown' });
  assert.equal(read, true, 'every listener of the event reads the mark');
  await new Promise((r) => setTimeout(r, 5));
  assert.equal(endpoints.acting(f.page), false, 'no mark is left after the event');
  await c.call('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 1, y: 2 });
  assert.deepEqual(f.input.at(-1), { type: 'mouseMoved', x: 1, y: 2 });
  const odd = await c.call('Input.dispatchMouseEvent', { type: 'mousePressed', x: 1, y: 2, button: 'back' });
  assert.match(odd.error?.message ?? '', /left, middle or right/);
  c.ws.close();
});

test('a press and a wheel over a frame from another site go to it; one the agent lost the page before is not given', async (t) => {
  const { endpoints, f, ws } = await served();
  t.after(() => endpoints.stop());
  const given: unknown[] = [];
  let looked = () => undefined as void;
  Object.assign(f.page.mainFrame, { framesInSubtree: payFrame.frames });
  f.page.debugger.sendCommand = async (method, params = {}, session) => {
    const p = params as Record<string, unknown>;
    if (method === 'DOM.getNodeForLocation') looked();
    if (method === 'Input.dispatchMouseEvent' && session) given.push([session, p.type, p.y]);
    return payFrame.answer(method, p, session);
  };
  const c = await connect(ws);
  await c.call('Input.dispatchMouseEvent', { type: 'mousePressed', x: 10, y: 120, button: 'left' });
  await c.call('Input.dispatchMouseEvent', { type: 'mouseWheel', x: 10, y: 130, deltaX: 0, deltaY: 5 });
  assert.deepEqual(given, [
    ['in-pay', 'mousePressed', 20],
    ['in-pay', 'mouseWheel', 30],
  ]);
  looked = () => endpoints.drop(f.page);
  void c.call('Input.dispatchMouseEvent', { type: 'mouseWheel', x: 10, y: 130, deltaX: 0, deltaY: 5 });
  await c.closed;
  await new Promise((r) => setTimeout(r, 5));
  assert.equal(given.length, 2);
});

test('the debugger is leased: the endpoint and the pick share one attach, and the last to let go detaches', async (t) => {
  const { endpoints, leases, f, ws } = await served();
  t.after(() => endpoints.stop());
  const a = await connect(ws);
  assert.deepEqual(f.asFocused, [], 'a connection alone leaves the page its own focus');
  await a.call('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 1, y: 2 });
  const pick = leases.take(f.page);
  assert.deepEqual([f.s.attaches, leases.count(f.page)], [1, 2]);
  await assert.rejects(connect(ws), /409/, 'one connection per page');
  a.ws.close();
  await a.closed;
  await new Promise((r) => setTimeout(r, 20));
  assert.deepEqual([f.s.attached, f.s.detaches, leases.count(f.page)], [true, 0, 1]);
  assert.deepEqual(f.asFocused, [true, false], 'the page acts as if it had the focus only while the agent acts on it');
  pick.give();
  pick.give();
  assert.deepEqual([f.s.attached, f.s.detaches, f.listeners('message'), f.listeners('detach')], [false, 1, 0, 1]);
});

test('what a console read turned on is off once its connection ends, though the app keeps the debugger', async (t) => {
  const { endpoints, leases, f, ws } = await served();
  t.after(() => endpoints.stop());
  leases.take(f.page); // as the app does for the life of a tab's page
  const visit = async (...methods: string[]) => {
    const c = await connect(ws);
    for (const m of methods) await c.call(m);
    c.ws.close();
    await c.closed;
    await new Promise((r) => setTimeout(r, 20));
    return f.sent.splice(0);
  };
  const read = ['Runtime.enable', 'Log.enable'];
  const off = ['Runtime.disable', 'Log.disable'];
  assert.deepEqual(await visit(...read), [...read, ...off]);
  assert.deepEqual(await visit('Page.enable'), ['Page.enable'], 'one that never turned it on turns nothing off');
  assert.deepEqual(await visit(...read), [...read, ...off], 'turned on anew, so each tells the next read what it kept');
});

test('Runtime stays on for an agent connected since, and goes off with its connection', async (t) => {
  const { endpoints, leases, f } = await served();
  t.after(() => endpoints.stop());
  leases.take(f.page);
  /** A connection that turns Runtime on, and whose end comes only when the test says so. */
  const joined = async () => {
    const ws = Object.assign(new EventEmitter(), { OPEN: 1, readyState: 1, resume() {}, close() {}, terminate() {}, send() {} });
    assert.ok(endpoints.join(f.page, ws as unknown as WebSocket));
    ws.emit('message', JSON.stringify({ id: 1, method: 'Runtime.enable' }));
    await new Promise((r) => setTimeout(r, 20));
    return ws;
  };
  const first = await joined();
  endpoints.drop(f.page);
  await endpoints.serve(f.page);
  const second = await joined();
  first.emit('close');
  assert.deepEqual(f.sent, ['Runtime.enable', 'Runtime.enable'], 'the second is not cut off');
  second.emit('close');
  assert.deepEqual(f.sent.slice(2), ['Runtime.disable']);
});

test('the scripts an agent gives new documents stay between its commands, one of each, until the page is no longer its', async (t) => {
  const { endpoints, leases, f, ws } = await served();
  t.after(() => endpoints.stop());
  leases.take(f.page);
  for (const source of ['dialogs', 'dialogs', 'other']) {
    const c = await connect(ws);
    await c.call('Page.addScriptToEvaluateOnNewDocument', { source });
    c.ws.close();
    await c.closed;
    await new Promise((r) => setTimeout(r, 20));
  }
  assert.deepEqual([...f.scripts.values()], ['dialogs', 'other']);
  assert.deepEqual(f.ran, [], 'the page answers its dialogs between commands');
  endpoints.drop(f.page);
  assert.deepEqual([[...f.scripts.values()], f.ran], [[], []], 'its own dialogs only once no document can get the scripts');
  await new Promise((r) => setTimeout(r, 20));
  assert.deepEqual(f.ran, [OWN_DIALOGS, OWN_DIALOGS], 'each frame of the page as it is has its own dialogs again');
  await endpoints.serve(f.page);
  endpoints.drop(f.page);
  await new Promise((r) => setTimeout(r, 20));
  assert.equal(f.ran.length, 2, 'a page no agent gave a script is left alone');
});

test('a script given as the page is taken away does not stay', async (t) => {
  const { endpoints, leases, f, ws } = await served();
  t.after(() => endpoints.stop());
  leases.take(f.page);
  const send = f.page.debugger.sendCommand;
  let go = () => {};
  const held = new Promise<void>((r) => (go = r));
  const asked = new Promise<void>((r) => {
    f.page.debugger.sendCommand = async (m, p) => {
      const did = await send(m, p);
      if (!m.startsWith('Page.add')) return did;
      r();
      await held;
      return did;
    };
  });
  const c = await connect(ws);
  void c.call('Page.addScriptToEvaluateOnNewDocument', { source: 'dialogs' });
  await asked;
  endpoints.drop(f.page);
  go();
  await new Promise((r) => setTimeout(r, 20));
  assert.deepEqual([[...f.scripts.values()], f.ran.length], [[], 2]);
});

test('a lease from before the developer tools took the page gives back nothing of a later attach', () => {
  const leases = new DebugLeases();
  const f = fakePage();
  const old = leases.take(f.page);
  f.s.attached = false;
  f.emit('detach', {}, 'replaced_with_devtools');
  assert.equal(old.held(), false);
  const pick = leases.take(f.page);
  old.give();
  assert.deepEqual([f.s.attached, f.s.attaches, f.s.detaches, leases.count(f.page), pick.held()], [true, 2, 0, 1, true]);
  pick.give();
  assert.deepEqual([f.s.attached, f.listeners('detach')], [false, 0]);
});

test('a page taken away runs nothing more of the connection it had, even a command already queued or a client that will not close', async (t) => {
  const { endpoints, f, ws } = await served();
  t.after(() => endpoints.stop());
  const c = await connect(ws);
  const inside = endpoints as unknown as { wss: { clients: Set<WebSocket> }; command: (...a: unknown[]) => Promise<void> };
  const [socket] = inside.wss.clients;
  let came = 0;
  const queued = new Promise<void>((r) => socket.on('message', () => ++came === 2 && r())); // after the endpoint's own listener
  const command = inside.command.bind(endpoints);
  let ended = 0;
  let settled = () => {};
  const bothEnded = new Promise<void>((r) => (settled = r));
  inside.command = async (...a) => {
    await command(...a);
    if (++ended === 2) settled();
  };
  let go = () => {};
  const first = new Promise<void>((r) => (go = r));
  let running = () => {};
  const firstRunning = new Promise<void>((r) => (running = r));
  const send = f.page.debugger.sendCommand;
  const asked: string[] = []; // the fake refuses a detached page, so a command run after the drop shows only here
  f.page.debugger.sendCommand = async (m, p) => {
    if (m.startsWith('Emulation.')) return {};
    asked.push(m);
    const answer = await send(m, p);
    if (asked.length === 1) {
      running();
      await first;
    }
    return answer;
  };
  void c.call('Runtime.enable');
  void c.call('Runtime.evaluate', { expression: 'document.activeElement.value' });
  await firstRunning;
  await queued;
  endpoints.drop(f.page);
  await c.closed;
  go();
  await bothEnded;
  assert.deepEqual(asked, ['Runtime.enable', 'Runtime.disable'], 'only what the end of its connection turns off');
});

test('opening the page’s developer tools ends the connection; with them open a new one is closed at once', async (t) => {
  const { endpoints, f, ws } = await served();
  t.after(() => endpoints.stop());
  const c = await connect(ws);
  f.s.attached = false;
  f.s.othersDebugger = true;
  f.emit('detach', {}, 'replaced_with_devtools');
  await c.closed;
  const again = await connect(ws);
  assert.equal(await new Promise((r) => again.ws.once('close', (code) => r(code))), 1013);
});

test('the token is in no log', async (t) => {
  const logged: string[] = [];
  const keep = { log: console.log, error: console.error, warn: console.warn };
  for (const k of ['log', 'error', 'warn'] as const) console[k] = (...a: unknown[]) => void logged.push(a.join(' '));
  t.after(() => Object.assign(console, keep));
  const { endpoints, base, ws } = await served();
  t.after(() => endpoints.stop());
  const c = await connect(ws);
  await c.call('Browser.close');
  await c.call('Runtime.evaluate');
  c.ws.send('not json');
  c.ws.close();
  await c.closed;
  await get(`${base}/json/list`, { Origin: 'x' });
  const token = base.split('/').pop()!;
  assert.ok(!logged.some((l) => l.includes(token)), logged.join('\n'));
});

test("the agent's input waits until the person's last press or key on the page is quiet; its reads do not wait", async (t) => {
  const endpoints = new PageEndpoints({ leases: new DebugLeases(), quiet: () => 150 });
  t.after(() => endpoints.stop());
  const f = fakePage();
  const base = await endpoints.serve(f.page);
  const list = (await get(`${base}/json/list`)).body as { webSocketDebuggerUrl: string }[];
  const c = await connect(list[0].webSocketDebuggerUrl);
  endpoints.personActed(f.page);
  let at = Date.now();
  await c.call('DOM.getDocument');
  assert.ok(Date.now() - at < 100, 'a read goes at once');
  at = Date.now();
  const typed = await c.call('Input.insertText', { text: 'hi' });
  assert.equal(typed.error, undefined, 'it waits, it is not refused');
  assert.ok(Date.now() - at >= 100, 'the input waited for quiet');
  assert.deepEqual(f.input, [{ text: 'hi' }]);
  at = Date.now();
  await c.call('Input.insertText', { text: '!' });
  assert.ok(Date.now() - at < 100, 'once quiet, input goes at once');
  c.ws.close();
});

test('a read goes past an input waiting for quiet, and an input whose page was served anew meanwhile is refused', async (t) => {
  const endpoints = new PageEndpoints({ leases: new DebugLeases(), quiet: () => 200 });
  t.after(() => endpoints.stop());
  const f = fakePage();
  const base = await endpoints.serve(f.page);
  const list = (await get(`${base}/json/list`)).body as { webSocketDebuggerUrl: string }[];
  const c = await connect(list[0].webSocketDebuggerUrl);
  endpoints.personActed(f.page);
  void c.call('Input.insertText', { text: 'pw' }); // its socket ends with the drop below: no answer comes
  await new Promise((r) => setTimeout(r, 20));
  const at = Date.now();
  await c.call('DOM.getDocument');
  assert.ok(Date.now() - at < 100, 'the read did not wait behind the input');
  endpoints.drop(f.page); // a password hold serves the page anew
  await new Promise((r) => setTimeout(r, 300));
  assert.deepEqual(f.input, [], 'the waiting input never reached the page');
});

test("a socket dialled back to the master is the page's one connection, under the same refusals", async (t) => {
  const { endpoints, f } = await served();
  const { WebSocketServer } = await import('ws');
  const wss = new WebSocketServer({ port: 0, host: '127.0.0.1' });
  t.after(() => {
    endpoints.stop();
    wss.close();
  });
  const took: boolean[] = [];
  wss.on('connection', (ws) => {
    ws.pause(); // as openDoor hands it over
    took.push(endpoints.join(f.page, ws));
  });
  await new Promise((r) => wss.once('listening', r));
  const url = `ws://127.0.0.1:${(wss.address() as { port: number }).port}`;
  const a = await connect(url);
  assert.deepEqual((await a.call('Page.navigate', { url: 'https://example.org/' })).result, { did: 'Page.navigate' });
  assert.match((await a.call('Network.getAllCookies')).error?.message ?? '', /reaches past this page/);
  const b = await connect(url);
  await b.closed;
  assert.deepEqual(took, [true, false], 'one at a time');
  a.ws.close();
  await a.closed;
  endpoints.drop(f.page);
  const c = await connect(url);
  await c.closed;
  assert.deepEqual(took, [true, false, false], 'a page no longer served takes none');
});

test('a command that takes the page to an address its agent may not go to is refused and never reaches the page', async (t) => {
  const endpoints = new PageEndpoints({
    leases: new DebugLeases(),
    astray: async (_page, url) => (url.includes('localhost') ? 'not your machine' : null),
  });
  t.after(() => endpoints.stop());
  const f = fakePage();
  const send = f.page.debugger.sendCommand.bind(f.page.debugger);
  f.page.debugger.sendCommand = async (method, params) => {
    const did = await send(method, params);
    if (method !== 'Page.getNavigationHistory') return did;
    return { entries: [{ id: 1, url: 'http://localhost:8731/' }, { id: 2, url: 'https://example.com/' }] }; // prettier-ignore
  };
  const base = await endpoints.serve(f.page);
  const c = await connect(`${base.replace('http', 'ws')}/devtools/page/page-7`);
  const goes = [
    ['Page.navigate', { url: 'http://localhost:8731/' }, 'not your machine'],
    ['Page.navigate', { url: 'https://example.com/' }, undefined],
    ['Page.navigateToHistoryEntry', { entryId: 1 }, 'not your machine'],
    ['Page.navigateToHistoryEntry', { entryId: 2 }, undefined],
  ] as const;
  for (const [method, params, why] of goes) assert.equal((await c.call(method, params)).error?.message, why, JSON.stringify(params));
  assert.deepEqual(
    f.sent.filter((m) => m.startsWith('Page.navigate')),
    ['Page.navigate', 'Page.navigateToHistoryEntry'],
  );
  c.ws.close();
});

test("a file a command names goes to the page from its agent's own folder only, by its real path, and not once the page changed hands", async (t) => {
  const made = fs.mkdtempSync(path.join(os.tmpdir(), 'hl-endpoint-'));
  const dir = fs.realpathSync(made);
  const look = { wait: Promise.resolve(), asked: () => {} };
  const files = (p: EndpointPage) => {
    look.asked();
    return look.wait.then(() => path.join(dir, `wt${p.id}`));
  };
  const endpoints = new PageEndpoints({ leases: new DebugLeases(), files });
  t.after(() => endpoints.stop());
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  fs.mkdirSync(path.join(dir, 'wt7'));
  fs.writeFileSync(path.join(dir, 'wt7', 'a.txt'), 'a');
  fs.writeFileSync(path.join(dir, 'secret.txt'), 's');
  const f = fakePage();
  const c = await connect(`${(await endpoints.serve(f.page)).replace('http', 'ws')}/devtools/page/page-7`);
  const [own, other] = [path.join(dir, 'wt7', '.', 'a.txt'), path.join(dir, 'secret.txt')];
  const drop = (files: string[]) => c.call('Input.dispatchDragEvent', { type: 'drop', x: 1, y: 1, data: { items: [], files } });
  assert.equal((await c.call('DOM.setFileInputFiles', { objectId: 'o', files: [own] })).error, undefined);
  assert.equal((await drop([own])).error, undefined);
  assert.match(
    (await c.call('DOM.setFileInputFiles', { objectId: 'o', files: [own, other] })).error?.message ?? '',
    /not a file in your worktree/,
  );
  assert.match((await drop([other])).error?.message ?? '', /not a file in your worktree/);
  assert.deepEqual(f.sent, ['DOM.setFileInputFiles', 'Input.dispatchDragEvent'], 'a refused file never reaches the page');
  assert.deepEqual(f.input, [{ type: 'drop', x: 1, y: 1, data: { items: [], files: [path.join(dir, 'wt7', 'a.txt')] } }]);
  let found = () => {};
  look.wait = new Promise((r) => (found = r));
  const asked = new Promise<void>((r) => (look.asked = r));
  void c.call('DOM.setFileInputFiles', { objectId: 'o', files: [own] });
  await asked;
  endpoints.drop(f.page); // its next agent's now, served and connected anew
  const next = await connect(`${(await endpoints.serve(f.page)).replace('http', 'ws')}/devtools/page/page-7`);
  found();
  await new Promise((r) => setTimeout(r, 50));
  assert.equal(f.sent.length, 2, 'a file looked at while the page changed hands does not go to it');
  next.ws.close();
});

test('what the page was refused comes with its log, before the answer and to the agent alone', async (t) => {
  const lines = ['Refused http://localhost:1/: why'];
  const endpoints = new PageEndpoints({ leases: new DebugLeases(), refusals: (p) => (p.id === 7 ? lines : []) });
  t.after(() => endpoints.stop());
  const f = fakePage();
  const base = await endpoints.serve(f.page);
  const c = await connect(`${base.replace('http', 'ws')}/devtools/page/page-7`);
  await c.call('Runtime.enable');
  assert.deepEqual(c.events, []);
  await c.call('Log.enable');
  const [e] = c.events as unknown as { method: string; params: { entry: { level: string; text: string } } }[];
  assert.deepEqual([c.events.length, e.method, e.params.entry.level, e.params.entry.text], [1, 'Log.entryAdded', 'error', lines[0]]);
  assert.deepEqual(f.sent, ['Runtime.enable', 'Log.enable'], 'nothing is run in the page for it');
});
