import { DaemonClient, memoryPair, type ClientOptions } from '@handline/client';
import { FakeDaemon, type FakeDaemonOptions } from '#src/daemon.ts';
import type { Role } from '@handline/contract';

export function setup(opts: { daemon?: FakeDaemonOptions; role?: Role; client?: string; reconnect?: ClientOptions['reconnect'] } = {}) {
  const daemon = new FakeDaemon(opts.daemon);
  const net = { down: false }; // while down, connecting fails like a refused socket
  return { daemon, net, client: second(daemon, net, opts) };
}

/** Another client on the same daemon. */
export function second(
  daemon: FakeDaemon,
  net: { down: boolean },
  opts: { role?: Role; client?: string; reconnect?: ClientOptions['reconnect']; name?: string; person?: string } = {},
) {
  return new DaemonClient({
    client: opts.client ?? 'web-test',
    reconnect: opts.reconnect ?? { minMs: 5, maxMs: 20 },
    connect: async () => {
      if (net.down) throw new Error('refused');
      const [a, b] = memoryPair();
      daemon.accept(b, { role: opts.role, name: opts.name, person: opts.person });
      return a;
    },
  });
}

/** Types into an agent's terminal as a person does: takes the input, types, gives the input back. */
export async function typeAt(client: DaemonClient, agent: string, text: string) {
  await client.takeInput(agent);
  const { terminal } = await client.call('terminal.open', { agent });
  await client.call('terminal.input', client.typedBytes(terminal, text, { enter: false }));
  await client.releaseInput(agent);
}

export const until = async (cond: () => boolean, what = 'condition') => {
  for (let i = 0; i < 400; i++) {
    if (cond()) return;
    await new Promise((r) => setTimeout(r, 5));
  }
  throw new Error(`timed out waiting for ${what}`);
};
export const flush = () => new Promise((r) => setTimeout(r, 15));
