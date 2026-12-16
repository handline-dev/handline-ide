// The shell's own connection, and this Mac's own relay door it may reach its master through (docs/relay.md).
import os from 'node:os';
import { DaemonClient } from '@handline/client';
import { unixSocketTransport } from '@handline/client-node';
import { ownConnection } from '#src/joined.ts';
import { loopbackDoor } from '#src/mode.ts';
import type { Own } from '#src/own.ts';

/** This Mac's daemon as its founder, or the master its home obeys once it is a runner. */
export const shellClient = (o: {
  home: string;
  socket: string;
  founder: boolean;
  key: () => string | null;
  relay: () => string | null;
}): DaemonClient =>
  new DaemonClient({
    client: 'electron',
    ...ownConnection({ ...o, userHome: os.homedir(), local: (signal) => unixSocketTransport(o.socket, signal) }),
  });

/** The own home's relay door at its daemon's listen port: null until `follow` is given the daemon, and while that does not run. */
export function ownRelay(listen: string | undefined) {
  let own: Pick<Own, 'daemon' | 'onDaemon'> | null = null;
  return {
    relay: () => (listen && own?.daemon().state === 'running' ? loopbackDoor(listen.slice(listen.lastIndexOf(':') + 1)) : null),
    /** `kept`, once the app keeps the daemon; `changed` is called as it starts and stops. */
    follow: (kept: Pick<Own, 'daemon' | 'onDaemon'>, changed: () => void) => {
      own = kept;
      kept.onDaemon(changed);
    },
  };
}
