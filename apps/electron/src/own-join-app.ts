// OwnJoin in Electron terms: the shell's connection for the calls, the own daemon's restart, a connection of its own for Leave's revoke,
// and the own cluster as the page lists it.
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { app } from 'electron';
import type { ShellCluster } from '@handline/app-core/shared';
import { DaemonClient, masterOf } from '@handline/client';
import { clearRemoved, joinedOf, masterTransport, refusedBy, removedOf } from '#src/joined.ts';
import type { ShellNotes } from '#src/notes.ts';
import { relayOf } from '#src/clusters.ts';
import { masterUrl } from '#src/mode.ts';
import { runsBoard, type Own } from '#src/own.ts';
import { OwnJoin } from '#src/own-join.ts';
import { protectedDir } from '#src/pair.ts';

/** This Mac's own daemon as a join of its home uses it: the shell's connection (its daemon as founder, or once joined the master it
 * obeys), the daemon itself, and the page's going to the new board. Read at the join: they are made after the clusters. */
export interface OwnAround {
  client(): Pick<DaemonClient, 'call' | 'hello'>;
  daemon(): Pick<Own, 'restartDaemon' | 'note'>;
  /** Whether the page loads again on the new board. */
  follow(): boolean;
  /** Its relay door (joined.ts masterTransport); null while it does not run. */
  relay(): string | null;
  socket: string;
}

/** How long a call made for a join or a Leave waits for its daemon. */
const ANSWER_MS = 15_000;

function inTime<T>(p: Promise<T>, what: string): Promise<T> {
  let timer: ReturnType<typeof setTimeout> | undefined;
  const late = new Promise<never>((_, no) => (timer = setTimeout(() => no(new Error(`${what} does not answer`)), ANSWER_MS)));
  return Promise.race([p, late]).finally(() => clearTimeout(timer));
}

export function ownJoinApp(o: {
  home: string;
  join: (link: string, home: string) => Promise<void>;
  own: OwnAround;
  notes: Pick<ShellNotes, 'keep' | 'tell'>;
}) {
  const joined = () => joinedOf(os.homedir(), o.home);
  const ask = (method: string, params: Record<string, unknown>) =>
    o.own.client().call(method as never, params as never) as Promise<unknown>;
  const join = new OwnJoin({
    home: o.home,
    pending: path.join(app.getPath('userData'), 'join-workspaces.json'),
    joined,
    workspaces: async () => {
      const r = await inTime(o.own.client().call('workspaces.list', {}), 'Handline service on this Mac');
      return r.workspaces.filter((w) => w.folder).map((w) => ({ name: w.name, folder: w.folder }));
    },
    leadsOthers: async () => {
      const r = await inTime(o.own.client().call('node.status', {}), 'Handline service on this Mac');
      return r.nodes.some((n) => n.id !== r.master.id);
    },
    join: o.join,
    runsBoard: () => runsBoard(o.own.socket),
    refused: (j) => refusedBy(j),
    restart: () => o.own.daemon().restartDaemon(),
    call: ask,
    once: async (j, calls) => {
      const c = new DaemonClient({ client: 'electron', connect: masterTransport(j, o.own.relay), token: j.master.token, reconnect: false });
      try {
        await inTime(c.start(), 'The main computer');
        await inTime(
          calls((method, params) => c.call(method as never, params as never) as Promise<unknown>),
          'The main computer',
        );
      } finally {
        c.close();
      }
    },
    forget: () => {
      const store = protectedDir(os.homedir(), o.home);
      fs.rmSync(path.join(store, 'master', 'credential'), { force: true });
    },
    changed: () => o.own.follow(),
    clusterName: () => o.own.client().hello?.capabilities.cluster?.name ?? '',
    note: (text) => o.notes.keep(text),
    tell: () => o.notes.tell(),
    removed: () => removedOf(os.homedir(), o.home),
    clearRemoved: () => clearRemoved(os.homedir(), o.home),
    log: (line) => o.own.daemon().note(line),
  });
  return {
    join,
    joined,
    client: () => o.own.client(),
    /** The master the own home obeys, by whatever it is known yet: the address it joined, the node its home kept, the shell's hello. */
    obeys: (host: string, node: string): boolean => {
      const j = joined();
      if (!j) return false;
      const said = masterOf(o.own.client().hello)?.node;
      const mine = [j.master.host, ...(j.also ?? []).map((d) => d.addr)];
      return mine.includes(host.toLowerCase()) || (!!node && (j.floor?.node === node || said === node));
    },
    /** The cluster the own home joined, as the page lists it ('' for its own board); none while it joined none. */
    listed: (): ShellCluster[] => {
      const j = joined();
      if (!j) return [];
      const { host: name, token } = j.master;
      return [{ id: '', name, daemon: masterUrl(j.master), ...relayOf(o.own.relay()), token, reachable: true, master: false }];
    },
  };
}
