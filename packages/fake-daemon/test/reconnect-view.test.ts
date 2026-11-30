import { test } from 'node:test';
import assert from 'node:assert/strict';
import { DaemonClient, memoryPair, type Transport } from '@handline/client';
import { FakeDaemon } from '#src/daemon.ts';
import { until } from '#src/helpers.ts';

// A daemon whose terminal.attach is refused while `refuse` is on, as for an agent whose session is not up yet after an update.
function gated(daemon: FakeDaemon) {
  const net = { refuse: false, connects: 0 };
  const connect = async (): Promise<Transport> => {
    net.connects++;
    const [client, server] = memoryPair();
    daemon.accept(server);
    const serve = server.onmessage!;
    server.onmessage = (m) => {
      const r = JSON.parse(m) as { id: number; method: string };
      if (net.refuse && r.method === 'terminal.attach')
        server.send(
          JSON.stringify({
            jsonrpc: '2.0',
            id: r.id,
            error: { code: -32000, message: 'no terminal', data: { code: 'refused', gate: 'no_terminal' } },
          }),
        );
      else serve(m);
    };
    return client;
  };
  return { net, connect };
}

test('a held terminal that cannot attach after a restart does not keep the connection from opening', { timeout: 5000 }, async () => {
  const daemon = new FakeDaemon();
  const { net, connect } = gated(daemon);
  const client = new DaemonClient({ client: 'web-pc', connect, reconnect: { minMs: 1, maxMs: 2 } });
  await client.start();
  await client.attachTerminal('handline.architect');
  net.refuse = true;
  daemon.dropConnections();
  await until(() => client.state === 'open', 'open again');
  await new Promise((r) => setTimeout(r, 30));
  assert.equal(net.connects, 2, 'one reconnect, not a loop');
  client.close();
});

test('a failed reconnect try says why', { timeout: 5000 }, async () => {
  const daemon = new FakeDaemon();
  let down = false;
  const client = new DaemonClient({
    client: 'web-pc',
    connect: async () => {
      if (down) throw new Error('connection refused');
      const [c, s] = memoryPair();
      daemon.accept(s);
      return c;
    },
    reconnect: { minMs: 1, maxMs: 2 },
  });
  await client.start();
  const said: string[] = [];
  client.onRetry((r) => said.push(r));
  down = true;
  daemon.dropConnections();
  await until(() => said.length > 0, 'a reason');
  assert.equal(said[0], 'connection refused');
  assert.equal(client.retryReason, 'connection refused');
  down = false;
  await until(() => client.state === 'open', 'back');
  assert.equal(client.retryReason, null);
  client.close();
});
