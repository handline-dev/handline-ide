import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import type { Event } from '@handline/client';
import { until } from '@handline/fake-daemon/helpers';
import { Desk, type Feed, type Ports } from '#src/desk.ts';
import { badgeText, noticeOf, type Notice } from '#src/notices.ts';
import { serveDir } from '#src/serve.ts';

const ev = (over: Partial<Event>): Event => ({
  cursor: 1,
  topic: 'notifications',
  type: 'stall',
  at: '2026-01-01T00:00:00Z',
  actor: null,
  agent: 'handline.architect',
  title: null,
  target: null,
  data: {},
  ...over,
});

/** The daemon's answers: requests.view with `n` waiting on the founder. */
const lists = (n: number, m: string) => (m === 'requests.view' ? { counts: { turn: n } } : {});

test("the badge shows the founder's turn, nothing for none, and 99+ past two digits", () => {
  assert.deepEqual([0, 1, 12, 99, 100, -1].map(badgeText), ['', '1', '12', '99', '99+', '']);
});

function ports() {
  const log = {
    badge: [] as string[],
    notices: [] as string[],
    withdrawn: [] as string[],
    clicks: [] as (() => void)[],
    opened: [] as Notice[],
    front: false,
  };
  const p: Ports = {
    setBadge: (t, n) => log.badge.push(n === 0 || t === String(n) ? t : `${t}/${n}`),
    notify: (n, on) => {
      log.notices.push(`${n.title} | ${n.body}${n.silent ? ' (silent)' : ''}`);
      log.clicks.push(on.click);
    },
    withdraw: (id) => log.withdrawn.push(id),
    front: () => log.front,
    open: (n) => log.opened.push(n),
  };
  return { log, p };
}

const opened = (cursor: number, item: { kind: string; id: string; agent: string | null }, notice: Record<string, unknown>) =>
  ev({ topic: 'for_you', type: 'for_you.opened', cursor, data: { item, count: 1, notice } });

test('a notice opens its item: a task, a proposal, a prompt at its agent, an account in Usage, a machine in Settings > Devices', () => {
  const at = (kind: string, id: string, agent: string | null = null) =>
    noticeOf(opened(1, { kind, id, agent }, { id: `${kind}:${id}`, kind: 'decide', title: 'T', body: 'B', silent: false }))?.target;
  assert.deepEqual(at('task', '41'), { screen: 'task', id: '41' });
  assert.deepEqual(at('proposal', '11'), { screen: 'proposals', id: '11' });
  assert.deepEqual(at('prompt', 'p9', 'lead'), { screen: 'agent', id: 'lead' });
  assert.deepEqual(at('machine', 'login:account2'), { screen: 'usage', id: '' });
  assert.deepEqual(at('machine', 'disk'), { screen: 'devices', id: '' });
  assert.equal(noticeOf(ev({ topic: 'for_you', type: 'for_you.opened', data: { item: {}, count: 1 } })), null);
  assert.equal(noticeOf(ev({ type: 'stall' })), null);
});

test("the desk shows each of the daemon's notices as written, from its own board and a master, once per id, replaces, withdraws, and holds them while a window is in front", async () => {
  const feed = () => {
    const h: { event?: (e: Event) => void } = {};
    const f = {
      h,
      state: 'open',
      onEvent: (fn: (e: Event) => void) => {
        h.event = fn;
        return () => {};
      },
      onGap: () => () => {},
      onState: () => () => {},
      subscribe: async () => undefined,
      call: async (m: string) => lists(0, m),
    };
    return f;
  };
  const own = feed();
  const master = feed();
  const { log, p } = ports();
  const desk = new Desk(own as unknown as Feed, p, () => [master as unknown as Feed]);
  await desk.start();
  desk.sync();
  const review = { id: 'task:42', kind: 'review', title: 'Review · handline', body: 'term-build: One board', silent: false };
  own.h.event!(opened(2, { kind: 'task', id: '42', agent: 'term-build' }, review));
  own.h.event!(opened(6, { kind: 'task', id: '42', agent: 'term-build' }, review)); // a replay
  own.h.event!(opened(3, { kind: 'task', id: '42', agent: 'term-build' }, { ...review, title: 'Decide · handline' })); // takes its place
  const done = { id: 'task:43', kind: 'done', title: 'Done · handline', body: 'architect: Plan', silent: true };
  master.h.event!(ev({ topic: 'for_you', type: 'for_you.notice', cursor: 8, data: { notice: done } }));
  log.front = true;
  own.h.event!(opened(4, { kind: 'task', id: '44', agent: null }, { ...review, id: 'task:44' }));
  own.h.event!(ev({ topic: 'for_you', type: 'for_you.closed', cursor: 5, data: { count: 0, withdraw: 'task:42' } }));
  assert.deepEqual(log.notices, [
    'Review · handline | term-build: One board',
    'Decide · handline | term-build: One board',
    'Done · handline | architect: Plan (silent)',
  ]);
  assert.deepEqual(log.withdrawn, ['own|task:42']);
  log.clicks[0]();
  log.clicks[2]();
  // A master's numbers are not this Mac's: its notice only shows the window.
  assert.deepEqual(
    log.opened.map((n) => n.target),
    [{ screen: 'task', id: '42' }, null],
  );
  desk.stop();
});

test("the badge follows the daemon's count on start, on for_you events and on reconnect", async () => {
  let unread = 3;
  const handlers: { event?: (e: Event) => void; state?: (s: string) => void } = {};
  const feed = {
    onEvent: (f: (e: Event) => void) => {
      handlers.event = f;
      return () => {};
    },
    onGap: () => () => {},
    state: 'open',
    onState: (f: (s: string) => void) => {
      handlers.state = f;
      return () => {};
    },
    subscribe: async () => {},
    call: async (m: string) => lists(unread, m),
  } as unknown as Feed;
  const { log, p } = ports();
  await new Desk(feed, p).start();
  assert.deepEqual(log.badge, ['3']);
  unread = 5;
  handlers.event!(ev({ topic: 'for_you', type: 'for_you.opened', cursor: 2 }));
  await until(() => log.badge.length === 2);
  unread = 0;
  handlers.state!('open');
  await until(() => log.badge.length === 3);
  assert.deepEqual(log.badge, ['3', '5', '']);
});

test('an event that says the count sets the badge without reading the count again', async () => {
  let calls = 0;
  const handlers: { event?: (e: Event) => void } = {};
  const feed = {
    onEvent: (f: (e: Event) => void) => {
      handlers.event = f;
      return () => {};
    },
    onGap: () => () => {},
    state: 'open',
    onState: () => () => {},
    subscribe: async () => {},
    call: async (m: string) => {
      calls++;
      return lists(1, m);
    },
  } as unknown as Feed;
  const { log, p } = ports();
  await new Desk(feed, p).start();
  handlers.event!(ev({ topic: 'for_you', type: 'for_you.opened', cursor: 2, data: { item: {}, count: 4 } }));
  handlers.event!(ev({ topic: 'for_you', type: 'for_you.changed', cursor: 3, data: { requests: { view: { counts: { turn: 2 } } } } }));
  assert.deepEqual(log.badge, ['1', '4', '2']);
  assert.equal(calls, 1);
});

test('a desk whose subscribe failed once subscribes on the next start, with its handlers added once', async () => {
  let fails = 1,
    listeners = 0;
  const feed = {
    onEvent: () => {
      listeners++;
      return () => {};
    },
    onGap: () => () => {},
    state: 'open',
    onState: () => () => {},
    subscribe: async () => {
      if (fails-- > 0) throw new Error('refused');
    },
    call: async (m: string) => lists(2, m),
  } as unknown as Feed;
  const { log, p } = ports();
  const desk = new Desk(feed, p);
  await assert.rejects(desk.start());
  assert.deepEqual(log.badge, []);
  await desk.start();
  assert.deepEqual(log.badge, ['2']);
  assert.equal(listeners, 1);
});

test('the built web app is served from a loopback port, any route falling back to the page', async () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'hl-electron-'));
  fs.mkdirSync(path.join(dir, 'assets'));
  fs.writeFileSync(path.join(dir, 'index.html'), '<div id="root"></div>');
  fs.writeFileSync(path.join(dir, 'assets', 'a.js'), 'x');
  const web = await serveDir(dir);
  try {
    assert.match(web.url, /^http:\/\/127\.0\.0\.1:\d+\/$/);
    const page = await fetch(web.url);
    assert.equal(await page.text(), '<div id="root"></div>');
    assert.match(page.headers.get('content-type') ?? '', /text\/html/);
    const js = await fetch(`${web.url}assets/a.js`);
    assert.equal(await js.text(), 'x');
    assert.match(js.headers.get('content-type') ?? '', /javascript/);
    assert.equal(await (await fetch(`${web.url}agents/x`)).text(), '<div id="root"></div>');
    assert.equal(await (await fetch(`${web.url}..%2f..%2fetc/passwd`)).text(), '<div id="root"></div>');
    assert.equal(await (await fetch(`${web.url}assets/`)).text(), '<div id="root"></div>'); // a directory is the page, not a listing
    // A malformed escape is answered, not thrown: the server keeps serving.
    assert.equal((await fetch(`${web.url}%E0%A4%A`)).status, 400);
    assert.equal((await fetch(web.url)).status, 200);
  } finally {
    web.close();
    fs.rmSync(dir, { recursive: true });
  }
});

test('the page keeps its port from launch to launch, and takes a free one when that port is held', async () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'hl-electron-'));
  fs.writeFileSync(path.join(dir, 'index.html'), 'page');
  const first = await serveDir(dir);
  const port = new URL(first.url).port;
  const second = await serveDir(dir, Number(port)); // held: it still comes up, elsewhere
  try {
    assert.notEqual(new URL(second.url).port, port);
    assert.equal(await (await fetch(second.url)).text(), 'page');
    first.close();
    const again = await serveDir(dir, Number(port));
    assert.equal(new URL(again.url).port, port);
    again.close();
  } finally {
    second.close();
    first.close();
    fs.rmSync(dir, { recursive: true });
  }
});

test('past 99 the badge and the tray line say 99+ while the exact count goes to the tray', async () => {
  const feed = {
    onEvent: () => () => {},
    onGap: () => () => {},
    state: 'open',
    onState: () => () => {},
    subscribe: async () => undefined,
    call: async (m: string) => lists(120, m),
  } as unknown as Feed;
  const { log, p } = ports();
  await new Desk(feed, p).start();
  assert.deepEqual(log.badge, ['99+/120']);
});

test("the badge sums every joined cluster's master, counts one joined later on sync, keeps the count of one reconnecting and drops one closed", async () => {
  const feed = (n: () => number) => {
    const h: { event?: (e: Event) => void } = {};
    const f = {
      h,
      state: 'open' as string,
      subscribed: [] as string[][],
      onEvent: (fn: (e: Event) => void) => {
        h.event = fn;
        return () => {};
      },
      onGap: () => () => {},
      onState: () => () => {},
      subscribe: async (t: string[]) => void f.subscribed.push(t),
      // a client not connected waits for the connection: the call would never answer
      call: (m: string) => (f.state === 'open' ? Promise.resolve(lists(n(), m)) : new Promise(() => {})),
    };
    return f;
  };
  let a = 2;
  let o = 1;
  const own = feed(() => o);
  const blue = feed(() => a);
  const masters: ReturnType<typeof feed>[] = [blue];
  const { log, p } = ports();
  const desk = new Desk(own as unknown as Feed, p, () => masters as unknown as Feed[]);
  await desk.start();
  desk.sync();
  await until(() => log.badge.at(-1) === '3');
  assert.deepEqual(blue.subscribed, [['for_you']]);
  a = 4;
  blue.h.event!(ev({ topic: 'for_you', type: 'for_you.changed', cursor: 3 }));
  await until(() => log.badge.at(-1) === '5');
  const green = feed(() => 10);
  masters.push(green);
  desk.sync();
  await until(() => log.badge.at(-1) === '15');
  blue.state = 'reconnecting';
  o = 2;
  own.h.event!(ev({ topic: 'for_you', type: 'for_you.changed', cursor: 4 }));
  await until(() => log.badge.at(-1) === '16');
  green.state = 'closed';
  own.h.event!(ev({ topic: 'for_you', type: 'for_you.changed', cursor: 5 }));
  await until(() => log.badge.at(-1) === '6');
  desk.stop();
});
