import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import type { Event } from '@handline/client';
import { flush, setup, until } from '@handline/fake-daemon/helpers';
import { Desk, type Feed, type Ports } from '#src/desk.ts';
import { badgeText, noticeFor, suppressed, type Notice } from '#src/notices.ts';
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

test('the four notifications events raise a notice naming what happened; other events raise none', () => {
  assert.equal(noticeFor(ev({ type: 'prompt_asked', title: 'Permission: Bash' }))?.title, 'handline.architect is asking');
  assert.equal(noticeFor(ev({ type: 'task_done', data: { task: 12 }, title: 'Chat tab' }))?.title, 'Task 12 done');
  assert.equal(noticeFor(ev({ type: 'stall' }))?.title, 'handline.architect is stalled');
  assert.equal(noticeFor(ev({ type: 'account_out', agent: null, data: { account: 'alpha' } }))?.title, 'Account alpha is out');
  assert.equal(
    noticeFor(ev({ type: 'account_out', agent: null, data: { account: 'alpha', label: 'Work' } }))?.title,
    'Account Work is out',
  );
  assert.equal(noticeFor(ev({ type: 'inbox.added', topic: 'inbox' })), null);
  assert.equal(noticeFor(ev({ type: 'something_new' })), null);
});

test('a notice names its agent by the name the daemon sends, in plain words', () => {
  const named = { agent: 'a7', data: { agent_name: 'architect' } };
  assert.equal(noticeFor(ev({ type: 'stall', ...named }))?.title, 'architect is stalled');
  const done = noticeFor(
    ev({
      type: 'task_done',
      agent: 'a7',
      data: {
        agent_name: 'architect',
        task: 3,
        task_title: '**Fix** `x`',
        result: 'see [PR](http://p) by <@a2>\n```marks\n[{"n":1}]\n```',
      },
    }),
  )!;
  assert.deepEqual([done.title, done.body, done.agent], ['Fix x', 'architect: see PR by @a2', 'a7']);
  assert.equal(noticeFor(ev({ type: 'prompt_asked', title: '## Allow `ls`?', ...named }))?.body, 'Allow ls?');
});

test('a notice is held back only while the window is focused on that agent', () => {
  const n = noticeFor(ev({ type: 'stall' }))!;
  assert.equal(suppressed(n, { focused: true, agent: 'handline.architect' }), true);
  assert.equal(suppressed(n, { focused: false, agent: 'handline.architect' }), false);
  assert.equal(suppressed(n, { focused: true, agent: 'handline.auditor' }), false);
  assert.equal(suppressed(n, { focused: true, agent: null }), false); // before the page has called screen
  assert.equal(
    suppressed(noticeFor(ev({ type: 'account_out', agent: null, data: { account: 'alpha' } }))!, { focused: true, agent: null }),
    false,
  );
});

const proposal = (over: Partial<Event> = {}): Event =>
  ev({ topic: 'proposals', type: 'proposal.raised', title: 'Add a reviewer', target: { screen: 'proposals', id: '5' }, ...over });

test('proposal.raised raises a notice with the proposal title as plain text; proposal.settled and other proposals events raise none', () => {
  const n = noticeFor(proposal())!;
  assert.deepEqual(
    [n.title, n.body, n.target, n.event],
    ['Proposal', 'Add a reviewer', { screen: 'proposals', id: '5' }, 'proposal.raised'],
  );
  assert.equal(noticeFor(proposal({ title: 'a\u0007b\nc\u0000' }))!.body, 'ab c');
  assert.equal(noticeFor(proposal({ title: 'x'.repeat(300) }))!.body.length, 200);
  assert.equal(noticeFor(proposal({ title: null }))!.body, 'A proposal is waiting');
  assert.equal(noticeFor(proposal({ type: 'proposal.settled' })), null);
});

test('a proposal notice is not held back by the agent on screen, even for a proposal of that agent', () => {
  const n = noticeFor(proposal({ agent: 'handline.architect' }))!;
  assert.equal(suppressed(n, { focused: true, agent: 'handline.architect' }), false);
});

test('the desk subscribes to proposals and raises a notice for proposal.raised only', async () => {
  const handlers: { event?: (e: Event) => void } = {};
  const asked: string[][] = [];
  const feed = {
    onEvent: (f: (e: Event) => void) => {
      handlers.event = f;
      return () => {};
    },
    onGap: () => () => {},
    state: 'open',
    onState: () => () => {},
    subscribe: async (t: string[]) => void asked.push(t),
    call: async (m: string) => lists(0, m),
  } as unknown as Feed;
  const { log, p } = ports();
  await new Desk(feed, p).start();
  assert.deepEqual(asked, [['for_you', 'notifications'], ['proposals']]);
  handlers.event!(proposal({ cursor: 2 }));
  handlers.event!(proposal({ cursor: 3, type: 'proposal.settled' }));
  handlers.event!(proposal({ cursor: 2 })); // a replayed cursor is not raised twice
  await flush();
  assert.deepEqual(log.notices, ['Proposal']);
  log.clicks[0]();
  assert.deepEqual(
    log.opened.map((n) => n.target),
    [{ screen: 'proposals', id: '5' }],
  );
});

test('a daemon that refuses the proposals topic still gives the badge and the other notices', async () => {
  const { daemon, client } = setup();
  daemon.unservedTopics.add('proposals'); // a daemon that does not serve proposals
  const { log, p } = ports();
  await client.start();
  const desk = new Desk(client, p);
  await desk.start();
  daemon.emit('notifications', 'stall', { agent: 'handline.architect' });
  await until(() => log.notices.length === 1, 'a notice');
  assert.equal(log.badge.length, 1); // the badge was set from the daemon's count
  // The refused topic is not kept: a later subscribe or a reconnect would send it again and be refused whole.
  await client.subscribe(['agents']);
  desk.stop();
  client.close();
});

test('a daemon that serves proposals raises the notice for proposal.raised', async () => {
  const { daemon, client } = setup();
  const { log, p } = ports();
  await client.start();
  const desk = new Desk(client, p);
  await desk.start();
  daemon.emit('proposals', 'proposal.raised', { title: 'Add a reviewer' });
  await until(() => log.notices.length === 1, 'a proposal notice');
  assert.deepEqual(log.notices, ['Proposal']);
  desk.stop();
  client.close();
});

function ports() {
  const log = {
    badge: [] as string[],
    notices: [] as string[],
    clicks: [] as (() => void)[],
    opened: [] as Notice[],
    screen: { focused: false, agent: null as string | null },
  };
  const p: Ports = {
    setBadge: (t, n) => log.badge.push(n === 0 || t === String(n) ? t : `${t}/${n}`),
    notify: (n, click, silent) => {
      log.notices.push(silent ? `${n.title} (silent)` : n.title);
      log.clicks.push(click);
    },
    screen: () => log.screen,
    open: (n) => log.opened.push(n),
  };
  return { log, p };
}

test('the desk raises one notice per event, none on screen, and a click opens that agent', async () => {
  const { daemon, client } = setup();
  const { log, p } = ports();
  await client.start();
  const desk = new Desk(client, p);
  await desk.start();
  daemon.emit('notifications', 'stall', { agent: 'handline.architect' });
  await until(() => log.notices.length === 1, 'a notice');
  log.screen = { focused: true, agent: 'handline.auditor' };
  daemon.emit('notifications', 'stall', { agent: 'handline.auditor' });
  daemon.emit('notifications', 'task_done', { agent: 'handline.pc-build', data: { task: 7 } });
  await until(() => log.notices.length === 2, 'the second notice');
  assert.deepEqual(log.notices, ['handline.architect is stalled', 'Task 7 done']);
  log.clicks[0]();
  assert.deepEqual(
    log.opened.map((n) => [n.agent, n.target, n.event]),
    [['handline.architect', { screen: 'agent', id: 'handline.architect' }, 'stall']],
  );
  desk.stop();
  client.close();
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

test('a push switch that is off holds back that notice only, from the next event on, and a daemon without the key raises all', async () => {
  const { daemon, client } = setup();
  const { log, p } = ports();
  await client.start();
  const desk = new Desk(client, p);
  await desk.start();
  daemon.emit('notifications', 'task_done', { agent: 'handline.pc', data: { task: 1 } });
  await until(() => log.notices.length === 1, 'a notice with every switch on');
  await client.call('setting.set', { key: 'push_task_done', value: false });
  daemon.emit('notifications', 'task_done', { agent: 'handline.pc', data: { task: 2 } });
  daemon.emit('notifications', 'stall', { agent: 'handline.pc' });
  await until(() => log.notices.length === 2, 'the stall');
  assert.deepEqual(log.notices, ['Task 1 done', 'handline.pc is stalled']);
  await client.call('setting.set', { key: 'push_task_done', value: true });
  daemon.emit('notifications', 'task_done', { agent: 'handline.pc', data: { task: 3 } });
  await until(() => log.notices.length === 3, 'the switch back on');
  desk.stop();
  client.close();
});

test('only while away holds back every notice while the window is focused, and sound off makes the notice silent', async () => {
  const { daemon, client } = setup();
  const { log, p } = ports();
  await client.start();
  const desk = new Desk(client, p);
  await desk.start();
  await client.call('setting.set', { key: 'push_only_away', value: true });
  await client.call('setting.set', { key: 'push_sound', value: false });
  log.screen = { focused: true, agent: 'handline.other' };
  daemon.emit('notifications', 'task_done', { agent: 'handline.pc', data: { task: 1 } });
  await flush();
  log.screen = { focused: false, agent: null };
  daemon.emit('notifications', 'task_done', { agent: 'handline.pc', data: { task: 2 } });
  await until(() => log.notices.length === 1, 'the notice while away');
  assert.deepEqual(log.notices, ['Task 2 done (silent)']);
  desk.stop();
  client.close();
});

test('a daemon that refuses settings.get raises every notice', async () => {
  const handlers: { event?: (e: Event) => void } = {};
  const feed = {
    onEvent: (f: (e: Event) => void) => {
      handlers.event = f;
      return () => {};
    },
    onGap: () => () => {},
    state: 'open',
    onState: () => () => {},
    subscribe: async () => undefined,
    call: async (m: string) => {
      if (m === 'settings.get') throw new Error('refused');
      return lists(0, m);
    },
  } as unknown as Feed;
  const { log, p } = ports();
  await new Desk(feed, p).start();
  handlers.event!(ev({ cursor: 9, type: 'task_done', data: { task: 4 } }));
  await until(() => log.notices.length === 1, 'the notice');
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
