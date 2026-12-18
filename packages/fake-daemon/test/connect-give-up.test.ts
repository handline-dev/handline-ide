import { test } from 'node:test';
import assert from 'node:assert/strict';
import { DaemonClient, memoryPair, type Transport } from '@handline/client';
import { FakeDaemon } from '#src/daemon.ts';
import { until } from '#src/helpers.ts';

// A network whose connects can hang, as a socket whose opening handshake is never answered: each hung connect is open until its signal
// gives it up, as a browser's WebSocket is until it is closed.
function hanging(daemon: FakeDaemon) {
  const net = { hang: false, connects: 0, opening: 0, peak: 0, givenUp: 0 };
  const connect = (signal: AbortSignal): Promise<Transport> => {
    net.connects++;
    if (!net.hang) {
      const [client, server] = memoryPair();
      daemon.accept(server);
      return Promise.resolve(client);
    }
    net.peak = Math.max(net.peak, ++net.opening);
    return new Promise((_, no) =>
      signal.addEventListener('abort', () => {
        net.opening--;
        net.givenUp++;
        no(new Error('gave up'));
      }),
    );
  };
  return { net, connect };
}

test('a first connect that never opens is given up at the deadline, and the next start opens', { timeout: 5000 }, async () => {
  const daemon = new FakeDaemon();
  const { net, connect } = hanging(daemon);
  net.hang = true;
  const client = new DaemonClient({ client: 'web-pc', connect, reconnect: { minMs: 1, maxMs: 2, tryMs: 50 } });
  const said: string[] = [];
  client.onRetry((r) => said.push(r));
  await assert.rejects(client.start(), /no answer in 0.05 s/);
  assert.deepEqual([net.opening, net.givenUp], [0, 1], 'the hung socket is closed at the deadline');
  assert.deepEqual(said, ['no answer in 0.05 s'], 'a failed first connect is told as a reconnect is');
  net.hang = false;
  await client.start();
  assert.equal(client.state, 'open');
  client.close();
});

test('a reconnect that never opens is given up at the deadline, and the next try opens', { timeout: 5000 }, async () => {
  const daemon = new FakeDaemon();
  const { net, connect } = hanging(daemon);
  const client = new DaemonClient({ client: 'web-pc', connect, reconnect: { minMs: 1, maxMs: 2, tryMs: 50 } });
  await client.start();
  net.hang = true;
  daemon.dropConnections();
  await until(() => net.givenUp > 2, 'hung tries given up');
  assert.equal(net.peak, 1, 'no socket left opening behind the next try');
  net.hang = false;
  await until(() => client.state === 'open', 'open again');
  client.close();
});

test('closing the client while a socket opens closes that socket', { timeout: 5000 }, async () => {
  const daemon = new FakeDaemon();
  const { net, connect } = hanging(daemon);
  net.hang = true;
  const client = new DaemonClient({ client: 'web-pc', connect });
  const started = client.start().catch((e: Error) => e.message);
  await until(() => net.opening === 1, 'the socket opening');
  client.close();
  assert.equal(await started, 'client closed');
  assert.deepEqual([net.opening, net.givenUp], [0, 1]);
});

test('a wake cuts a first connect that hangs once a try of it failed, not the first', { timeout: 5000 }, async () => {
  const daemon = new FakeDaemon();
  const { net, connect } = hanging(daemon);
  net.hang = true;
  let tryMs = 20;
  const client = new DaemonClient({ client: 'web-pc', connect, reconnect: { minMs: 1, maxMs: 2, tryMs: () => tryMs } });
  const first = client.start().catch((e: Error) => e.message);
  client.retryNow();
  assert.equal(await first, 'no answer in 0.02 s');
  assert.equal(net.connects, 1);
  tryMs = 60_000;
  const second = client.start();
  await until(() => net.connects === 2, 'a try in flight');
  net.hang = false;
  client.retryNow();
  await second;
  assert.deepEqual([client.state, net.connects], ['open', 3]);
  client.close();
});
