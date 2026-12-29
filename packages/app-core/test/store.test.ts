// The store keeps the connection, the caller, the error line, notes and the open agent page; the rest lives in the query cache,
// tested in `@handline/app-data` and app-core test/model.test.ts. An agent gone while its page is open is tested below.
import { mock, test } from 'node:test';
import assert from 'node:assert/strict';
import { RpcError, type DaemonClient } from '@handline/client';
import { Store, type StoreNotice } from '#src/store.ts';
import { setup, until } from '@handline/fake-daemon/helpers';

const ARCH = 'handline.architect'; // idle with a session
const TB = 'handline.term-build'; // parked, no session

async function open() {
  const s = setup();
  const store = new Store(s.client);
  await store.start();
  return { ...s, store };
}

test('the store knows who the caller is and which methods the daemon lets it call', async () => {
  const { store, client } = await open();
  assert.equal(store.conn, 'open');
  assert.ok(store.me);
  assert.equal(store.can('agents.list'), true);
  assert.equal(store.can('no.such.method'), false);
  client.close();
});

test("a failure the person asked about reads as the gate's sentence, and a lost connection says nothing", async () => {
  const { store, client } = await open();
  store.reportError('start', new RpcError('refused', 'its account is at the wall', { hint: 'try later' }));
  assert.match(store.error!, /^Couldn't start: /);
  store.dismissError();
  assert.equal(store.error, null);
  store.reportError('start', new RpcError('transport', 'closed'));
  assert.equal(store.error, null);
  store.fail('daemon unreachable');
  assert.equal(store.error, 'daemon unreachable');
  client.close();
});

test('a refusal with gate update tells to update the app in one short line, the whole reason kept', async () => {
  const { store, client } = await open();
  const reason = 'This version of the app can no longer set notices. Update the app to use them.';
  store.reportError('Set notices', new RpcError('refused', 'refused', { reason, gate: 'update' }));
  assert.equal(store.error, 'Update the app to use this');
  const heard: StoreNotice[] = [];
  store.onNotice((n) => heard.push(n));
  store.reportError('Set notices', new RpcError('refused', 'refused', { reason, gate: 'update' }));
  assert.equal(heard[0]?.reason, reason);
  client.close();
});

test('each notice reaches the listeners: a failure with its retry, and a result; a stopped listener hears no more', async () => {
  const { store, client } = await open();
  const heard: StoreNotice[] = [];
  const off = store.onNotice((n) => heard.push(n));
  let again = 0;
  store.reportError('Save', new RpcError('refused', 'busy. Later.'), () => again++);
  store.say('Saved');
  assert.deepEqual(
    heard.map((n) => [n.level, n.text]),
    [
      ['fail', "Couldn't save: busy."],
      ['ok', 'Saved'],
    ],
  );
  heard[0]?.retry?.();
  assert.equal(again, 1);
  off();
  store.fail('gone');
  assert.equal(heard.length, 2);
  assert.equal(store.error, 'gone');
  client.close();
});

test('opening an agent page starts on Chat, Terminal is a tab away, and closing it detaches', async () => {
  const { store, client } = await open();
  await store.openAgent(TB);
  assert.equal(store.page!.agent, TB);
  assert.equal(store.page!.tab, 'chat');
  store.setTab('terminal');
  assert.equal(store.page!.tab, 'terminal');
  await store.openAgent(ARCH); // opening another closes the first
  assert.equal(store.page!.agent, ARCH);
  await store.closeAgent();
  assert.equal(store.page, null);
  store.setTab('chat'); // no page: nothing happens
  assert.equal(store.page, null);
  client.close();
});

test('a structured agent opens with no terminal view, and closing it detaches nothing', async () => {
  const { store, client } = await open();
  await store.openAgent('handline.auditor');
  assert.equal(store.page!.agent, 'handline.auditor');
  assert.equal(store.page!.view, null);
  assert.equal(store.error, null);
  await store.closeAgent();
  assert.equal(store.page, null);
  client.close();
});

test('a lost connection shows as the state and the open page stays open through the reconnect', async () => {
  const { store, daemon, net } = await open();
  await store.openAgent(ARCH);
  net.down = true;
  daemon.dropConnections();
  await until(() => store.conn === 'reconnecting');
  net.down = false;
  await until(() => store.conn === 'open');
  assert.equal(store.page!.agent, ARCH);
  store.stop();
});

test('two quick openAgent calls end with the later page; the earlier agent is not left attached', async () => {
  const { store, client } = await open();
  const detached: string[] = [];
  const detach = client.detachTerminal.bind(client);
  client.detachTerminal = (a: string) => {
    detached.push(a);
    return detach(a);
  };
  // the earlier call is slow to attach, so it finishes after the later one has opened its page
  const attach = client.attachTerminal.bind(client);
  client.attachTerminal = async (a: string) => {
    if (a === ARCH) await new Promise((r) => setTimeout(r, 40));
    return attach(a);
  };
  const first = store.openAgent(ARCH);
  await new Promise((r) => setTimeout(r, 5));
  const second = store.openAgent(TB);
  await Promise.all([first, second]);
  assert.equal(store.page!.agent, TB);
  assert.equal(detached.filter((a) => a === ARCH).length, 1); // attached late, then detached by the stale call
  assert.equal(store.error, null); // being overtaken is not a failure
  await Promise.all([store.openAgent(TB), store.openAgent(TB)]);
  assert.equal(store.page!.agent, TB);
  store.stop();
});

test('quick repeats of the same agent leave no terminal attached after close', async () => {
  const { store, client, daemon } = await open();
  const attach = client.attachTerminal.bind(client);
  client.attachTerminal = async (a: string) => {
    if (a === ARCH) await new Promise((r) => setTimeout(r, 40));
    return attach(a);
  };
  const attached = () =>
    [...(daemon as unknown as { conns: Set<{ attached: Set<string> }> }).conns].reduce((n, c) => n + c.attached.size, 0);
  const first = store.openAgent(ARCH);
  await new Promise((r) => setTimeout(r, 5));
  await Promise.all([first, store.openAgent(ARCH)]);
  assert.equal(attached(), 1);
  await store.closeAgent();
  assert.equal(attached(), 0);
  store.stop();
});

test('a failed open leaves no page and says why', async () => {
  const { store, client } = await open();
  client.attachTerminal = async () => {
    throw new RpcError('refused', 'the agent has no terminal');
  };
  await store.openAgent(TB);
  assert.equal(store.page, null);
  assert.match(store.error!, /no terminal/);
  store.stop();
});

test('stop clears the open page so a restart begins clean', async () => {
  const { store } = await open();
  await store.openAgent(ARCH);
  store.stop();
  assert.equal(store.page, null);
});

test('an agent that is removed while its page is open closes the page and says so', async () => {
  const { store, daemon, client } = await open();
  await store.openAgent(ARCH);
  daemon.emit('agents', 'agent.removed', { agent: ARCH });
  await until(() => store.page === null, 'page closed');
  assert.match(store.error!, /was removed/);
  client.close();
});

test('a failure shows the first sentence of the reason and drops a hint that is a command', async () => {
  const { store, client } = await open();
  store.reportError(
    'Start',
    new RpcError('refused', 'account alpha is at 96% of its limit. It would not start.', { hint: 'use --force to override' }),
  );
  assert.equal(store.error, "Couldn't start: account alpha is at 96% of its limit.");
  client.close();
});

test('the connection is lost once it has been gone for 5 s, at a first connect or after one, until it is open again', () => {
  mock.timers.enable({ apis: ['setTimeout'] });
  let say = (_: string) => {};
  const client = {
    state: 'connecting',
    onState: (f: typeof say) => {
      say = f;
      return () => {};
    },
    onEvent: () => () => {},
    onRetry: () => () => {},
    start: () => new Promise(() => {}),
    close: () => {},
  };
  const to = (st: string) => say((client.state = st));
  const store = new Store(client as unknown as DaemonClient);
  void store.start();
  mock.timers.tick(4_999);
  assert.equal(store.lost, false);
  mock.timers.tick(1);
  assert.equal(store.lost, true);
  to('open');
  assert.equal(store.lost, false);
  to('reconnecting');
  mock.timers.tick(4_000);
  store.resumeConnection();
  mock.timers.tick(4_000);
  assert.equal(store.lost, false, 'foreground starts a fresh grace period');
  to('open');
  to('reconnecting');
  mock.timers.tick(4_999);
  assert.equal(store.lost, false, 'a restart ridden out starts the count again');
  mock.timers.tick(1);
  assert.equal(store.lost, true);
  store.stop();
  mock.timers.reset();
});

test('what the app has is true up to the last word heard from the daemon; a launch that reaches none says that of its kept copy', async () => {
  const { store, client, daemon, net } = await open();
  await until(() => store.heardAt !== null);
  const kept = store.caller()!;
  net.down = true;
  daemon.dropConnections();
  await until(() => store.conn === 'reconnecting');
  const heard = store.heardAt!;
  await new Promise((r) => setTimeout(r, 30));
  assert.equal(store.heardAt, heard, 'a failed try moves it no further');
  client.close();

  const unreached = { heardAt: null } as unknown as DaemonClient;
  const launch = new Store(unreached);
  launch.restore({ ...kept, at: 1_000 });
  assert.equal(launch.heardAt, 1_000);
  const { at: _, ...older } = kept;
  const old = new Store(unreached);
  old.restore(older);
  assert.equal(old.heardAt, null, 'a copy kept without its time');
});
