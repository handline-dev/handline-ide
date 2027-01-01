// running.list and running.stop: what agents left running, one of each state, until it is stopped.
import type { Timestamp } from '@handline/contract';
import { invalidParams } from '#src/errors.ts';
import { MASTER_NODE } from '#src/lentnode.ts';

type Thing = {
  id: string;
  node: string;
  agent: string | null;
  kind: 'server' | 'simulator' | 'app';
  name: string;
  folder: string | null;
  ports: number[];
  listeners?: { address: string; port: number }[];
  since: Timestamp;
  memory_bytes: number;
  state: 'left_over' | 'in_use' | 'asked' | 'web_tab';
  reason: string | null;
  stops_at: Timestamp | null;
  task: number | null;
};

/** What each daemon has had stopped, by its sessions map, which is its own. */
const gone = new WeakMap<object, Set<string>>();

function things(agent: string | null, at: Timestamp): Thing[] {
  const later: Timestamp = new Date(Date.parse(at) + 18 * 60_000).toISOString();
  const thing = (id: number, rest: Pick<Thing, 'kind' | 'name' | 'ports' | 'state'> & Partial<Thing>): Thing => ({
    id: `${MASTER_NODE}/${id}.1`,
    node: MASTER_NODE,
    agent,
    folder: '/work/shop',
    listeners: [],
    since: at,
    memory_bytes: 400 << 20,
    reason: null,
    stops_at: null,
    task: null,
    ...rest,
  });
  return [
    thing(1, {
      kind: 'server',
      name: 'node serve.js',
      ports: [5173],
      listeners: [{ address: '127.0.0.1', port: 5173 }],
      state: 'left_over',
      stops_at: later,
    }),
    thing(2, {
      kind: 'server',
      name: 'node preview.js',
      ports: [4173],
      listeners: [{ address: '0.0.0.0', port: 4173 }],
      state: 'asked',
      reason: 'A preview to look at',
    }),
    thing(3, { kind: 'simulator', name: 'iOS Simulator', ports: [], state: 'in_use', folder: null }),
  ];
}

export function runningList(owner: object, agent: string | null, at: Timestamp) {
  const stopped = gone.get(owner);
  return { things: things(agent, at).filter((t) => !stopped?.has(t.id)) };
}

export function runningStop(owner: object, at: Timestamp, ids: unknown) {
  if (!Array.isArray(ids) || !ids.length || ids.some((id) => typeof id !== 'string' || !id.includes('/'))) {
    throw invalidParams('ids is the ids of running.list to stop', 'ids');
  }
  const running = new Set(runningList(owner, null, at).things.map((t) => t.id));
  const stopped = gone.get(owner) ?? new Set<string>();
  gone.set(owner, stopped);
  return {
    results: (ids as string[]).map((id) => {
      const was = running.has(id);
      if (was) stopped.add(id);
      return { id, stopped: was, said: was ? null : 'it is not running' };
    }),
  };
}
