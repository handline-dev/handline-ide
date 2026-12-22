import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { NavigateTo } from '@handline/app-core/shared';
import { makeApi, type Ipc } from '#src/api.ts';
import { Cli, CHANNELS, Connection, fromWindow, Settings, Update, type Sender } from '#src/bridge.ts';
import { browserSignIn, BrowserSignInCancelled } from '#src/browser-signin.ts';
import { ClusterCalls } from '#src/cluster-calls.ts';
import { UpdateChannelCalls } from '#src/update-calls.ts';

const ORIGIN = 'http://127.0.0.1:5000';
const top: Sender = { senderFrame: { url: `${ORIGIN}/#/agents/x`, parent: null } };

test("only the window's top frame on the served origin may call", () => {
  assert.equal(fromWindow(top, ORIGIN), true);
  assert.equal(fromWindow({ senderFrame: { url: `${ORIGIN}/`, parent: {} } }, ORIGIN), false); // a child frame
  assert.equal(fromWindow({ senderFrame: { url: 'http://127.0.0.1:6000/', parent: null } }, ORIGIN), false); // another port
  assert.equal(fromWindow({ senderFrame: { url: 'https://evil.example/', parent: null } }, ORIGIN), false);
  assert.equal(fromWindow({ senderFrame: { url: 'not a url', parent: null } }, ORIGIN), false);
  assert.equal(fromWindow({ senderFrame: null }, ORIGIN), false);
});

function fakeIpc() {
  const calls: [string, unknown][] = [];
  const push = new Map<string, (e: unknown, arg: unknown) => void>();
  const ipc: Ipc & { fail?: Error } = {
    async invoke(channel, arg) {
      calls.push([channel, arg]);
      if (ipc.fail) throw ipc.fail;
      return { ok: true };
    },
    on: (c, f) => void push.set(c, f),
  };
  return {
    ipc,
    calls,
    click: (to: NavigateTo) => push.get(CHANNELS.navigate)!(null, to),
    fullScreen: (on: boolean) => push.get(CHANNELS.fullScreen)!(null, on),
    wake: () => push.get(CHANNELS.wake)!(null, undefined),
  };
}

test('the page API says api 1 and sends each call on its own channel', async () => {
  const { ipc, calls } = fakeIpc();
  const api = makeApi(ipc);
  assert.equal(api.api, 1);
  assert.deepEqual(await api.minSize!({ width: 1, height: 1 }), { ok: true });
  assert.deepEqual(await api.browserSignInCancel!(), { ok: true });
  assert.deepEqual(await api.accountSignInCancel!(), { ok: true });
  assert.deepEqual(calls, [
    [CHANNELS.minSize, { width: 1, height: 1 }],
    [CHANNELS.browserSignInCancel, undefined],
    [CHANNELS.account, { action: 'cancelSignIn' }],
  ]);
});

test('onFullScreen tells the state at once and each change, until it is stopped', () => {
  const f = fakeIpc();
  const api = makeApi(f.ipc);
  const seen: boolean[] = [];
  const off = api.onFullScreen!((on) => seen.push(on));
  f.fullScreen(true);
  f.fullScreen(false);
  off();
  f.fullScreen(true);
  assert.deepEqual(seen, [false, true, false]);
});

test("the page's token is the one at load, then the last the shell sent; '' is none", () => {
  const push = new Map<string, (e: unknown, arg: unknown) => void>();
  const ipc: Ipc = { invoke: async () => ({}), on: (c, f) => void push.set(c, f) };
  const api = makeApi(ipc, { token: 'first' });
  assert.equal(api.token!(), 'first');
  push.get(CHANNELS.deviceToken)!(null, 'second');
  assert.equal(api.token!(), 'second');
  push.get(CHANNELS.deviceToken)!(null, '');
  assert.equal(api.token!(), null);
});

test('onWake hears each wake until it is stopped', () => {
  const f = fakeIpc();
  const api = makeApi(f.ipc);
  let woke = 0;
  const off = api.onWake!(() => woke++);
  f.wake();
  off();
  f.wake();
  assert.equal(woke, 1);
});

test('a call that the shell fails comes back as a result, not a throw', async () => {
  const f = fakeIpc();
  f.ipc.fail = new Error('no handler');
  const r = await makeApi(f.ipc).minSize!({ width: 1, height: 1 });
  assert.deepEqual(r, { ok: false, code: 'bad_request', message: 'no handler' });
});

test('a click reaches the listener; a click before any listener is kept and delivered once to the first', () => {
  const { ipc, click } = fakeIpc();
  const api = makeApi(ipc);
  const to = { screen: 'agent', id: 'handline.architect', event: 'stall' };
  click(to); // before the page registered
  const got: NavigateTo[] = [];
  const off = api.onNavigate((t) => got.push(t));
  assert.deepEqual(got, [to]);
  const second: NavigateTo[] = [];
  api.onNavigate((t) => second.push(t));
  assert.deepEqual(second, []); // delivered once
  click({ screen: 'task', id: '4', event: 'task_done' });
  assert.equal(got.length, 1); // the newest listener has it
  assert.equal(second.length, 1);
  off(); // already replaced: does not drop the newer listener
  click({ screen: 'task', id: '5', event: 'task_done' });
  assert.equal(second.length, 2);
});

test('follow and the update check only from the window', async () => {
  const seen: unknown[] = [];
  const c = new Connection(ORIGIN, {
    build: () => ({ sha: 'abc123def456', canRestart: false }),
    pairAgain: async () => ({ token: 't', failure: null }),
    restartDaemon: async () => undefined,
    follow: () => ({ sha: 'abc1234', state: 'available', next: 'def5678' }),
    check: async () => {
      seen.push('check');
      return 'none' as const;
    },
  });
  const evil: Sender = { senderFrame: { url: 'https://evil.example/', parent: null } };
  assert.deepEqual(c.follow(top), { ok: true, following: true, sha: 'abc1234', state: 'available', next: 'def5678' });
  assert.equal(c.follow(evil).ok, false);
  assert.deepEqual(await c.checkUpdate(top), { ok: true, found: 'none' });
  assert.equal((await c.checkUpdate(evil)).ok, false);
  assert.deepEqual(seen, ['check']);
});

test('the page lists, joins, signs in with an invite, leaves and takes over clusters only from the window and with the right arguments', async () => {
  const seen: unknown[] = [];
  const finished: boolean[] = [];
  let useBrowser = false;
  const blue = { id: 'abcd0123', name: 'Blue Harbor', daemon: 'wss://m.local:7443/rpc', token: 't', reachable: true, master: false };
  const c = new ClusterCalls(ORIGIN, {
    list: () => [blue],
    join: async (i) => {
      if (i.code === 'bad') throw new Error('Command failed: /app/bin/hl device join https://example.test/join/synthetic');
      seen.push(i);
      return blue;
    },
    signIn: async (link, provider) => {
      if (link.endsWith('/cancelled')) throw new BrowserSignInCancelled('Not signed in');
      if (provider === 'github') throw new Error('Not signed in');
      return provider ? 'mina.k@example.com' : '';
    },
    browserCode: async (provider) => {
      if (useBrowser) return browserSignIn({ server: 'https://a.test', provider, open: () => undefined });
      if (provider === 'github') throw new Error('Not signed in');
      return { code: 'one-time', verifier: 'v', finish: (ok) => void finished.push(ok) };
    },
    decline: async (link) => void seen.push(`decline ${link}`),
    leave: async (id) => void seen.push(id),
    promote: async (id) => {
      if (id !== 'abcd0123') throw new Error('this machine keeps no copy of the board');
      return { number: 2, handed_over: true };
    },
  });
  const evil: Sender = { senderFrame: { url: 'https://evil.example/', parent: null } };
  assert.deepEqual(c.list(top), { ok: true, clusters: [blue] });
  assert.equal(c.list(evil).ok, false);
  assert.deepEqual(await c.join(top, { address: 'a.ts.net', code: 'c' }), { ok: true, ...blue });
  assert.equal((await c.join(top, { address: 'a.ts.net', code: 'c', extra: 'x' })).ok, false);
  assert.equal((await c.join(top, { code: 7 })).ok, false);
  assert.equal((await c.join(evil, { link: 'handline://x' })).ok, false);
  assert.deepEqual(await c.join(top, { address: 'a.ts.net', code: 'bad' }), {
    ok: false,
    code: 'cannot_join',
    message: 'Could not join the cluster',
  });
  const INVITE = 'https://handline.dev/join/t1';
  assert.deepEqual(await c.join(top, { link: INVITE, name: 'Mina K' }), { ok: true, ...blue });
  assert.deepEqual(await c.signIn(top, { link: INVITE }), { ok: true, email: '' });
  assert.deepEqual(await c.signIn(top, { link: INVITE, provider: 'google' }), { ok: true, email: 'mina.k@example.com' });
  assert.deepEqual(await c.signIn(top, { link: INVITE, provider: 'github' }), {
    ok: false,
    code: 'cannot_sign_in',
    message: 'Not signed in',
  });
  assert.equal((await c.signIn(top, { link: INVITE, provider: 'apple' })).ok, false);
  assert.equal((await c.signIn(top, { provider: 'google' })).ok, false);
  assert.deepEqual(await c.signIn(top, { link: `${INVITE}/cancelled`, provider: 'google' }), {
    ok: false,
    code: 'cancelled',
    message: 'Not signed in',
  });
  assert.equal((await c.signIn(evil, { link: INVITE, provider: 'google' })).ok, false);
  assert.deepEqual(await c.browserCode(top, 'google'), { ok: true, code: 'one-time', verifier: 'v' });
  assert.deepEqual(await c.browserCode(top, 'github'), { ok: false, code: 'cannot_sign_in', message: 'Not signed in' });
  assert.equal((await c.browserCode(top, 'apple')).ok, false);
  assert.equal((await c.browserCode(evil, 'google')).ok, false);
  assert.equal(c.browserDone(evil, { code: 'one-time', ok: true }).ok, false);
  assert.equal(c.browserDone(top, { code: 'other', ok: true }).ok, false);
  assert.deepEqual(c.browserDone(top, { code: 'one-time', ok: true }), { ok: true });
  assert.equal(c.browserDone(top, { code: 'one-time', ok: true }).ok, false, 'told once');
  useBrowser = true;
  const pending = c.browserCode(top, 'github');
  assert.equal(c.browserCancel(evil).ok, false);
  assert.deepEqual(c.browserCancel(top), { ok: true });
  assert.deepEqual(await pending, { ok: false, code: 'cancelled', message: 'Not signed in' });
  assert.deepEqual(finished, [true]);
  assert.deepEqual(await c.decline(top, INVITE), { ok: true });
  assert.equal((await c.decline(top, 7)).ok, false);
  assert.equal((await c.decline(evil, INVITE)).ok, false);
  assert.deepEqual(await c.leave(top, 'abcd0123'), { ok: true });
  assert.equal((await c.leave(top, '../x')).ok, false);
  assert.equal((await c.leave(evil, 'abcd0123')).ok, false);
  assert.deepEqual(seen, [
    { address: 'a.ts.net', code: 'c' },
    { link: 'https://handline.dev/join/t1', name: 'Mina K' },
    `decline ${INVITE}`,
    'abcd0123',
  ]);
  assert.deepEqual(await c.promote(top, 'abcd0123'), { ok: true, number: 2, handed_over: true });
  assert.deepEqual(await c.promote(top, '0000ffff'), {
    ok: false,
    code: 'cannot_promote',
    message: 'No board on this device',
  });
  assert.equal((await c.promote(top, '../x')).ok, false);
  assert.equal((await c.promote(evil, 'abcd0123')).ok, false);
});

test("update channel: read and picked only from the window, one of the three, only on a build that reads updates and not on a Mac that runs its master's version", () => {
  let now: 'stable' | 'nightly' | 'canary' | null = 'nightly';
  let following = false;
  const picked: string[] = [];
  const source = 'https://github.com/o/r/releases/download/mac-nightly';
  const u = new UpdateChannelCalls(ORIGIN, {
    get: () => now,
    set: (c) => void picked.push(c),
    version: () => '0.1.9',
    source: () => source,
    ahead: () => false,
    setAhead: (on) => void aheads.push(on),
    following: () => following,
    repo: 'o/r',
  });
  const aheads: boolean[] = [];
  const [on, off] = [true, false]; // the IPC argument as the page sends it
  const top: Sender = { senderFrame: { url: `${ORIGIN}/`, parent: null } };
  const evil: Sender = { senderFrame: { url: 'https://evil.example/', parent: null } };
  assert.deepEqual(u.get(top), { ok: true, channel: 'nightly', version: '0.1.9', source, ahead: false, following: false, repo: 'o/r' });
  assert.deepEqual(u.setAhead(top, on), { ok: true });
  assert.equal(u.setAhead(top, 'yes').ok, false);
  assert.equal(u.setAhead(evil, off).ok, false);
  assert.deepEqual(aheads, [true]);
  assert.equal(u.get(evil).ok, false);
  assert.deepEqual(u.set(top, 'canary'), { ok: true });
  assert.equal(u.set(top, 'edge').ok, false);
  assert.equal(u.set(evil, 'stable').ok, false);
  following = true;
  assert.deepEqual(u.get(top), { ok: true, channel: 'nightly', version: '0.1.9', source, ahead: false, following: true, repo: 'o/r' });
  assert.equal(u.set(top, 'stable').ok, false);
  following = false;
  now = null;
  assert.equal(u.set(top, 'stable').ok, false);
  assert.equal(u.setAhead(top, on).ok, false);
  assert.deepEqual(picked, ['canary']);
});

test('settings: only get and set with checked arguments reach the daemon, and only from the window', async () => {
  const calls: unknown[][] = [];
  const s = new Settings(ORIGIN, {
    get: async (agent) => {
      calls.push(['get', agent]);
      return { values: {} } as never;
    },
    set: async (params) => {
      calls.push(['set', params]);
      return { accepted: true } as never;
    },
  });
  const evil: Sender = { senderFrame: { url: 'https://evil.example/', parent: null } };
  assert.equal((await s.get(evil, {})).ok, false);
  assert.equal((await s.set(evil, { key: 'keep_awake', value: 'on' })).ok, false);
  const badSet = [
    undefined,
    null,
    {},
    { key: 'Bad Key', value: 1 },
    { key: 'dev_mode', value: true }, // a daemon setting the page does not edit
    { key: 'keep_awake' },
    { key: 'keep_awake', value: null },
    { key: 'keep_awake', value: {} },
    { key: 'keep_awake', value: Infinity },
    { key: 'keep_awake', value: 'on', reset: true },
    { key: 'keep_awake', reset: false },
    { key: 'keep_awake', value: 'on', method: 'agent.remove' },
    { key: 'keep_awake', value: 'on', agent: '' },
    { key: 'keep_awake', value: 'on', agent: 7 },
  ];
  for (const a of badSet) assert.deepEqual({ ...(await s.set(top, a)), message: '' }, { ok: false, code: 'bad_request', message: '' });
  for (const a of [[], 'x', { agent: 7 }, { extra: 1 }])
    assert.deepEqual({ ...(await s.get(top, a)), message: '' }, { ok: false, code: 'bad_request', message: '' });
  assert.deepEqual(calls, []);
  assert.equal((await s.get(top, undefined)).ok, true);
  assert.equal((await s.get(top, { agent: 'a.b' })).ok, true);
  assert.equal((await s.set(top, { key: 'keep_awake', value: 'on', agent: 'a.b' })).ok, true);
  assert.equal((await s.set(top, { key: 'push_done', reset: true })).ok, true);
  assert.deepEqual(calls, [
    ['get', undefined],
    ['get', 'a.b'],
    ['set', { key: 'keep_awake', value: 'on', agent: 'a.b' }],
    ['set', { key: 'push_done', reset: true }],
  ]);
});

test('settings: a daemon refusal comes back as a result, never a throw', async () => {
  const refuse = Object.assign(new Error('not allowed'), { code: 'refused' });
  const s = new Settings(ORIGIN, { get: () => Promise.reject(refuse), set: () => Promise.reject(new Error('down')) });
  assert.deepEqual(await s.get(top, {}), { ok: false, code: 'refused', message: 'not allowed' });
  assert.deepEqual(await s.set(top, { key: 'keep_awake', value: 'on' }), { ok: false, code: 'unavailable', message: 'down' });
});

test('the page sees and links the carried hl only from the window, and a refusal comes back as a sentence', () => {
  let linked = 0;
  const cli = new Cli(ORIGIN, {
    state: () => ({ bundled: true, linked: false, link: '/h/.local/bin/hl' }),
    link: () => {
      if (linked++) throw new Error('/h/.local/bin/hl is already a file: remove it first');
    },
  });
  const evil: Sender = { senderFrame: { url: 'https://evil.example/', parent: null } };
  assert.deepEqual(cli.state(top), { ok: true, bundled: true, linked: false, link: '/h/.local/bin/hl' });
  assert.equal(cli.state(evil).ok, false);
  assert.deepEqual(cli.link(top), { ok: true });
  assert.deepEqual(cli.link(top), { ok: false, code: 'cannot_link', message: '/h/.local/bin/hl is already a file: remove it first' });
  assert.equal(cli.link(evil).ok, false);
  assert.equal(linked, 2);
});

test('settings: the status bar resource area keys reach the daemon', async () => {
  const sent: unknown[] = [];
  const s = new Settings(ORIGIN, {
    get: async () => ({}) as never,
    set: async (c) => {
      sent.push(c);
      return { accepted: true } as never;
    },
  });
  const changes = { keep_awake: 'on' };
  for (const [key, value] of Object.entries(changes)) assert.equal((await s.set(top, { key, value })).ok, true, key);
  assert.deepEqual(
    sent,
    Object.entries(changes).map(([key, value]) => ({ key, value })),
  );
});

test('the page asks for the app build and restarts the daemon only from the window; a refusal carries its reason', async () => {
  const c = new Connection(ORIGIN, {
    build: () => ({ sha: 'abc123def456', canRestart: true }),
    pairAgain: async () => ({ token: 't', failure: null }),
    restartDaemon: async () => {
      throw new Error('build-go.sh: undefined: x');
    },
    follow: () => null,
    check: async () => null,
  });
  const win = { senderFrame: { url: `${ORIGIN}/`, parent: null } };
  const frame = { senderFrame: { url: `${ORIGIN}/`, parent: {} } };
  assert.deepEqual(c.build(win), { ok: true, sha: 'abc123def456', canRestart: true });
  assert.equal(c.build(frame).ok, false);
  assert.deepEqual(await c.restartDaemon(win), { ok: false, code: 'cannot_restart', message: 'build-go.sh: undefined: x' });
  assert.equal((await c.restartDaemon(frame)).ok, false);
});

test('the update notice reads its state and presses its buttons only from the window, with one of the four words', () => {
  const pressed: string[] = [];
  const view = { phase: 'ready' as const, step: '', fraction: 0, reason: '', version: '', page: '', downloaded: false };
  const u = new Update(ORIGIN, { view: () => view, act: (w) => void pressed.push(w), details: () => void pressed.push('details') });
  const evil: Sender = { senderFrame: { url: 'https://evil.example/', parent: null } };
  assert.deepEqual(u.view(top), { ok: true, ...view });
  assert.equal(u.view(evil).ok, false);
  assert.deepEqual(u.act(top, 'restart'), { ok: true });
  assert.deepEqual(u.act(top, 'details'), { ok: true });
  for (const arg of ['quit', 1, null, undefined, {}]) assert.equal(u.act(top, arg).ok, false);
  assert.equal(u.act(evil, 'restart').ok, false);
  assert.deepEqual(pressed, ['restart', 'details']);
});
