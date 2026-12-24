import { test } from 'node:test';
import assert from 'node:assert/strict';
import { DebugLeases } from '#src/debug-lease.ts';
import { agentSize } from '#src/web-endpoint.ts';
import { freeName, onlyDownloading, openDownloads, saveInto, showDownload } from '#src/web-download.ts';
import { metrics, sizeOf, TabSizes, type SizedPage } from '#src/web-size.ts';

function fakePage() {
  const s = { attached: false, devtools: false, sent: [] as string[] };
  const on = new Map<string, Set<() => void>>();
  const emit = (ev: string) => [...(on.get(ev) ?? [])].forEach((f) => f());
  const page: SizedPage = {
    isDestroyed: () => false,
    debugger: {
      isAttached: () => s.attached,
      attach() {
        if (s.devtools) throw new Error('Another debugger is already attached');
        s.attached = true;
      },
      detach() {
        s.attached = false;
        emit('detach');
      },
      on: (ev: string, f: () => void) => void (on.get(ev) ?? on.set(ev, new Set()).get(ev)!).add(f),
      removeListener: (ev: string, f: () => void) => void on.get(ev)?.delete(f),
      sendCommand: async (m: string, p?: object) => void s.sent.push(p && 'width' in p ? `${m} ${(p as { width: number }).width}` : m),
    },
    on: (ev: string, f: () => void) => void (on.get(ev) ?? on.set(ev, new Set()).get(ev)!).add(f),
    removeListener: (ev: string, f: () => void) => void on.get(ev)?.delete(f),
  };
  const openDevTools = () => {
    s.devtools = true;
    page.debugger.detach();
  };
  const closeDevTools = () => {
    s.devtools = false;
    emit('devtools-closed');
  };
  return { page, s, openDevTools, closeDevTools };
}

test('a size holds the page and is set again after the developer tools close', async () => {
  const leases = new DebugLeases();
  const sizes = new TabSizes({ leases });
  const { page, s, openDevTools, closeDevTools } = fakePage();
  await sizes.set('t', { size: { width: 393, height: 852 }, pane: { width: 800, height: 600 } });
  assert.equal(s.attached, false, 'no page yet');
  await sizes.show('t', page);
  assert.deepEqual(s.sent, ['Emulation.setDeviceMetricsOverride 393']);
  assert.equal(leases.count(page), 1);
  openDevTools();
  await sizes.set('t', { pane: { width: 700, height: 600 } });
  assert.equal(s.sent.length, 1, 'not set while the developer tools have the page');
  closeDevTools();
  await new Promise((r) => setImmediate(r));
  assert.equal(s.sent.length, 2);
  await sizes.set('t', { size: null });
  assert.equal(s.attached, false, 'the pane size lets the page go');
  assert.equal(sizes.tabOf(page), 't');
});

test('the pane size clears the override while an agent still holds the page', async () => {
  const leases = new DebugLeases();
  const sizes = new TabSizes({ leases });
  const { page, s } = fakePage();
  await sizes.show('t', page);
  await sizes.set('t', { size: { width: 1280, height: 800 } });
  const agent = leases.take(page);
  await sizes.set('t', { size: null });
  assert.deepEqual(s.sent, ['Emulation.setDeviceMetricsOverride 1280', 'Emulation.clearDeviceMetricsOverride']);
  assert.equal(s.attached, true);
  agent.give();
  assert.equal(s.attached, false);
});

test('a size is cut to the pane where it is larger', () => {
  assert.deepEqual(metrics({ width: 820, height: 1180 }, { width: 410, height: 2000 }), {
    width: 410,
    height: 1180,
    deviceScaleFactor: 0,
    mobile: false,
  });
  assert.equal(metrics({ width: 393, height: 852 }, null).width, 393);
  assert.equal(sizeOf(null), null);
  for (const bad of [{ width: 0, height: 5 }, { width: 1.5, height: 5 }, { width: 10_001, height: 5 }, {}, undefined])
    assert.equal(sizeOf(bad), undefined);
});

test("an agent's size is the tab's; 0 by 0 and clear are the pane's own", () => {
  assert.deepEqual(agentSize('Emulation.setDeviceMetricsOverride', { width: 390, height: 844 }), { width: 390, height: 844 });
  assert.equal(agentSize('Emulation.setDeviceMetricsOverride', { width: 0, height: 0 }), null);
  assert.equal(agentSize('Emulation.clearDeviceMetricsOverride', {}), null);
  assert.throws(() => agentSize('Emulation.setDeviceMetricsOverride', { width: -1, height: 5 }));
});

test('a download takes a free name in the folder and says how it ended', () => {
  const taken = new Set(['/d/a.pdf', '/d/a (1).pdf']);
  assert.equal(
    freeName('/d', 'a.pdf', (p) => taken.has(p)),
    '/d/a (2).pdf',
  );
  assert.equal(
    freeName('/d', '../../x', () => false),
    '/d/x',
  );
  assert.equal(
    freeName('/d', '..', () => false),
    '/d/download',
  );
  const told: string[] = [];
  const save = saveInto(
    () => '/nowhere-' + process.pid,
    (name, ok) => told.push(`${name} ${ok}`),
  );
  const items = [0, 1].map(() => {
    let done: (e: unknown, s: 'completed' | 'cancelled' | 'interrupted') => void = () => undefined;
    const item = {
      path: '',
      getFilename: () => 'r.csv',
      getURL: () => 'https://x/r.csv',
      setSavePath: (p: string) => void (item.path = p),
      once: (_: 'done', f: typeof done) => void (done = f),
    };
    save(null, item);
    return { item, done: (st: 'completed' | 'cancelled') => done(null, st) };
  });
  assert.notEqual(items[0].item.path, items[1].item.path, 'two at once get two names');
  items[0].done('completed');
  items[1].done('cancelled');
  assert.deepEqual(told, ['r.csv true']);
});

test("Show in Finder reveals only a file of that name directly in Downloads, asked by the window's top frame", () => {
  const origin = 'http://127.0.0.1:5000';
  const top = { senderFrame: { url: `${origin}/`, parent: null } };
  const shown: string[] = [];
  const show = (e: typeof top | { senderFrame: null }, name: unknown) =>
    showDownload({ e, origin, name, dir: '/dl', reveal: (p) => shown.push(p), exists: (p) => p === '/dl/r (1).csv' }).ok;
  assert.equal(show(top, 'r (1).csv'), true);
  assert.deepEqual(shown, ['/dl/r (1).csv']);
  for (const name of ['r.csv', '../dl/r (1).csv', 'x/r (1).csv', '..', '.hidden', '', 7, 'a'.repeat(256)])
    assert.equal(show(top, name), false, String(name));
  assert.equal(show({ senderFrame: null }, 'r (1).csv'), false);
  assert.equal(shown.length, 1);
  const opened: string[] = [];
  const open = (e: typeof top | { senderFrame: null }, arg?: unknown) =>
    openDownloads({ e, origin, arg, dir: '/dl', open: (p) => opened.push(p) }).ok;
  assert.equal(open(top), true);
  assert.equal(open(top, '/etc'), false, 'it opens Downloads only');
  assert.equal(open({ senderFrame: null }), false);
  assert.deepEqual(opened, ['/dl']);
});

test('a popup that opened only to download is closed; a page or a tab that downloads stays', () => {
  const page = (type: string, url: string, { back = false } = {}) => ({
    getType: () => type,
    getURL: () => url,
    navigationHistory: { canGoBack: () => back },
  });
  const item = { getURL: () => 'https://x/f.zip' };
  assert.equal(onlyDownloading(page('window', 'https://x/f.zip'), item), true);
  assert.equal(onlyDownloading(page('window', ''), item), true);
  assert.equal(onlyDownloading(page('window', 'https://x/'), item), false);
  assert.equal(onlyDownloading(page('window', 'https://x/f.zip', { back: true }), item), false);
  assert.equal(onlyDownloading(page('webview', 'https://x/f.zip'), item), false);
});

const PHONE = { width: 393, height: 852, touch: true };

test('a held page is laid out as a phone, and its own size comes back when the hold ends', async () => {
  const sizes = new TabSizes({ leases: new DebugLeases() });
  const { page, s } = fakePage();
  await sizes.set('t', { size: { width: 800, height: 600 } });
  await sizes.show('t', page);
  s.sent.length = 0;
  await sizes.view('t', PHONE, 'hold');
  assert.deepEqual(s.sent, ['Emulation.setDeviceMetricsOverride 393', 'Emulation.setTouchEmulationEnabled']);
  s.sent.length = 0;
  await sizes.release('t');
  assert.deepEqual(s.sent, ['Emulation.setDeviceMetricsOverride 800', 'Emulation.setTouchEmulationEnabled']);
});

test('a pick made during a hold is the size after it, and the hold stays', async () => {
  const sizes = new TabSizes({ leases: new DebugLeases() });
  const { page, s } = fakePage();
  await sizes.show('t', page);
  await sizes.view('t', PHONE, 'hold');
  s.sent.length = 0;
  await sizes.set('t', { size: { width: 1000, height: 700 } });
  assert.deepEqual(s.sent, [], 'the phone layout stays');
  await sizes.release('t');
  assert.equal(s.sent[0], 'Emulation.setDeviceMetricsOverride 1000');
});

test('a hold on a tab that had no size of its own ends in the pane size', async () => {
  const sizes = new TabSizes({ leases: new DebugLeases() });
  const { page, s } = fakePage();
  await sizes.show('t', page);
  await sizes.view('t', PHONE, 'hold');
  s.sent.length = 0;
  await sizes.release('t');
  assert.equal(s.attached, false);
});

test('a page opened at a view loses it to the first size the person picks', async () => {
  const sizes = new TabSizes({ leases: new DebugLeases() });
  const { page, s } = fakePage();
  await sizes.view('t', PHONE, 'open');
  await sizes.show('t', page);
  assert.equal(s.sent[0], 'Emulation.setDeviceMetricsOverride 393');
  await sizes.set('t', { size: { width: 1000, height: 700 } });
  assert.ok(s.sent.includes('Emulation.setDeviceMetricsOverride 1000'));
  await sizes.release('t');
  assert.equal(s.sent.at(-1), 'Emulation.setTouchEmulationEnabled');
});
