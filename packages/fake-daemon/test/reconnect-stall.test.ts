import { test } from 'node:test';
import assert from 'node:assert/strict';
import { DaemonClient, memoryPair, type Transport } from '@handline/client';
import { FakeDaemon } from '#src/daemon.ts';
import { until } from '#src/helpers.ts';

// A daemon reached through a network that can stall, as after a sleep: a connect that never opens, or a method whose call is never answered.
function stalling(daemon: FakeDaemon) {
  const net = { connects: 0, stallConnect: false, mute: new Set<string>(), closed: 0 };
  const connect = (): Promise<Transport> => {
    net.connects++;
    if (net.stallConnect) return new Promise(() => {});
    const [client, server] = memoryPair();
    daemon.accept(server);
    const serve = server.onmessage!;
    server.onmessage = (m) => {
      if (!net.mute.has((JSON.parse(m) as { method: string }).method)) serve(m);
    };
    const close = client.close.bind(client);
    client.close = () => {
      net.closed++;
      close();
    };
    return Promise.resolve(client);
  };
  return { net, connect };
}

async function opened(daemon: FakeDaemon, tryMs: number) {
  const s = stalling(daemon);
  const client = new DaemonClient({ client: 'web-pc', connect: s.connect, reconnect: { minMs: 1, maxMs: 2, tryMs } });
  await client.start();
  const said: string[] = [];
  client.onRetry((r) => said.push(r));
  return { ...s, client, said };
}

test('a reconnect whose connect never opens is given up at the deadline and tried again', { timeout: 5000 }, async () => {
  const daemon = new FakeDaemon();
  const { net, client, said } = await opened(daemon, 50);
  net.stallConnect = true;
  daemon.dropConnections();
  await until(() => said.length > 0, 'a reason');
  assert.equal(said[0], 'no answer in 0.05 s');
  net.stallConnect = false;
  await until(() => client.state === 'open', 'open again');
  client.close();
});

test('a reconnect whose hello is never answered closes that connection at the deadline and tries again', { timeout: 5000 }, async () => {
  const daemon = new FakeDaemon();
  const { net, client, said } = await opened(daemon, 50);
  net.mute.add('hello');
  daemon.dropConnections();
  await until(() => said.length > 0, 'a reason');
  assert.equal(said[0], 'no answer in 0.05 s');
  assert.ok(net.closed >= 1, 'the stalled connection is closed');
  net.mute.clear();
  await until(() => client.state === 'open', 'open again');
  client.close();
});

test('a held terminal whose attach is never answered does not hold the connection from opening', { timeout: 5000 }, async () => {
  const daemon = new FakeDaemon();
  const { net, client, said } = await opened(daemon, 50);
  await client.attachTerminal('handline.architect'); // local-ref-ok: an agent the fake daemon seeds
  net.mute.add('terminal.attach');
  daemon.dropConnections();
  await until(() => client.state === 'open', 'open again');
  await new Promise((r) => setTimeout(r, 100));
  assert.equal(client.state, 'open');
  assert.deepEqual(said, [], 'the stalled attach fails no try');
  assert.equal(net.connects, 2, 'one reconnect');
  client.close();
});

test('a wake drops the try in flight and tries again at once', { timeout: 5000 }, async () => {
  const daemon = new FakeDaemon();
  const { net, client, said } = await opened(daemon, 60_000);
  net.stallConnect = true;
  daemon.dropConnections();
  await until(() => net.connects === 2, 'a try in flight');
  net.stallConnect = false;
  client.retryNow();
  await until(() => client.state === 'open', 'open again');
  assert.equal(net.connects, 3);
  assert.deepEqual(said, [], 'a woken try is no failure');
  client.close();
});

test('a wake while open does nothing', { timeout: 5000 }, async () => {
  const daemon = new FakeDaemon();
  const { net, client } = await opened(daemon, 50);
  client.retryNow();
  await new Promise((r) => setTimeout(r, 20));
  assert.equal(client.state, 'open');
  assert.equal(net.connects, 1);
  client.close();
});

test('closing during a stalled try ends it at once and says no retry', { timeout: 5000 }, async () => {
  const daemon = new FakeDaemon();
  const { net, client, said } = await opened(daemon, 60_000);
  net.stallConnect = true;
  daemon.dropConnections();
  await until(() => net.connects === 2, 'a try in flight');
  client.close();
  await new Promise((r) => setTimeout(r, 20));
  assert.equal(client.state, 'closed');
  assert.deepEqual(said, []);
  assert.equal(net.connects, 2);
});
