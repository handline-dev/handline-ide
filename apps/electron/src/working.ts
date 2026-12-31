// How many agents are mid-turn, for the tray's first line and the two questions: the list is read once a connection, and its events
// keep the count from there. It takes a connection of its own: a resume replays a limited number of events over all of a connection's
// topics, and the agents' many would push out the notices the desk waits for.
import type { DaemonClient, Event } from '@handline/client';
import { untilUp } from '#src/clusters.ts';

/** The part of the client the count uses. */
export type WorkingFeed = Pick<DaemonClient, 'start' | 'onEvent' | 'onGap' | 'onState' | 'onResume' | 'subscribe' | 'call'>;

/** How long after a read the daemon refused it is asked again. */
const AGAIN_MS = 10_000;

type Row = { key: string; state?: string; owner?: string; hired_from?: string };

/** Tells the count as it changes, and null while the daemon does not answer. */
export function countWorking(client: WorkingFeed, tell: (n: number | null) => void): void {
  /** The agents mid-turn; null until a read answers. */
  let running: Set<string> | null = null;
  let owners = new Map<string, string | undefined>();
  /** What events said while a read was out, by the agent, each at its cursor. */
  let moved: Map<string, { on: boolean; at: number }> | null = null;
  /** The newest event when the read that answered began: one at or before it (a resume's replay) is older than the answer. */
  let floor = 0;
  let reads = 0;
  let again: ReturnType<typeof setTimeout> | undefined;

  // Another person's seat of an agent is not an agent of its own: agents.list leaves it out, so its events count for nothing.
  const seat = (a: Row) => a.hired_from !== undefined && owners.has(a.hired_from) && owners.get(a.hired_from) !== a.owner;
  const set = (key: string, on: boolean) => {
    if (on) running?.add(key);
    else running?.delete(key);
  };
  const read = async () => {
    clearTimeout(again);
    const mine = ++reads;
    const since = (moved = new Map());
    try {
      const { agents, cursor = 0 } = (await client.call('agents.list', {})) as { agents: Row[]; cursor?: number };
      if (mine !== reads) return;
      floor = cursor;
      owners = new Map(agents.map((a) => [a.key, a.owner]));
      running = new Set(agents.filter((a) => a.state === 'running').map((a) => a.key));
      for (const [key, { on, at }] of since) if (at > floor) set(key, on);
    } catch {
      if (mine !== reads) return;
      running = null;
      again = setTimeout(() => void read(), AGAIN_MS);
    }
    moved = null;
    tell(running?.size ?? null);
  };
  const heard = (e: Event) => {
    if (e.type !== 'agent.changed' && e.type !== 'agent.removed') return;
    const a = e.data as unknown as Row;
    if (e.type === 'agent.changed' && seat(a)) return;
    const on = e.type === 'agent.changed' && a.state === 'running';
    moved?.set(a.key, { on, at: e.cursor });
    if (running && e.cursor > floor) {
      set(a.key, on);
      tell(running.size);
    }
  };

  client.onEvent(heard);
  client.onGap(() => void read());
  client.onResume(() => void read()); // a daemon that restarted says nothing of what changed with it
  client.onState((s) => {
    if (s === 'open') return;
    reads++; // an answer on its way is of the connection that went
    clearTimeout(again);
    running = moved = null;
    tell(null);
  });
  void (async () => {
    await untilUp(() => client.start());
    await untilUp(() => client.subscribe(['agents']));
    await read();
  })();
}
