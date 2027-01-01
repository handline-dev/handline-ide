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

function things(all: string[], at: Timestamp): Thing[] {
  const agents = all.filter((key) => !/(stopped|steady)/.test(key));
  const ago = (minutes: number): Timestamp => new Date(Date.parse(at) - minutes * 60_000).toISOString();
  const later: Timestamp = new Date(Date.parse(at) + 18 * 60_000).toISOString();
  const thing = (id: number, rest: Pick<Thing, 'kind' | 'name' | 'ports' | 'state'> & Partial<Thing>): Thing => ({
    id: `${MASTER_NODE}/${id}.1`,
    node: MASTER_NODE,
    agent: agents[id % agents.length] ?? null,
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
      task: 13503,
      since: ago(60),
    }),
    thing(2, {
      kind: 'server',
      name: 'node preview.js',
      since: ago(1500),
      memory_bytes: 210 << 20,
      ports: [4173],
      listeners: [{ address: '0.0.0.0', port: 4173 }],
      state: 'asked',
      reason: 'A preview to look at',
    }),
    thing(3, {
      kind: 'simulator',
      name: 'iOS Simulator',
      since: ago(35),
      memory_bytes: 2200 * 1024 * 1024,
      task: 13503,
      ports: [],
      state: 'in_use',
      folder: null,
    }),
    thing(4, { kind: 'app', name: 'Test app', since: ago(7200), ports: [], state: 'left_over', memory_bytes: 800 << 20 }),
    thing(5, {
      kind: 'server',
      name: 'Development server',
      since: ago(300),
      ports: [3000],
      listeners: [{ address: '127.0.0.1', port: 3000 }],
      state: 'left_over',
      memory_bytes: 200 << 20,
    }),
    thing(6, {
      kind: 'server',
      name: 'Web preview',
      since: ago(180),
      memory_bytes: 120 << 20,
      ports: [8080],
      listeners: [{ address: '127.0.0.1', port: 8080 }],
      state: 'web_tab',
    }),
    thing(8, {
      id: 'n-d-studio/8.1',
      kind: 'server',
      name: 'vite',
      since: ago(11),
      memory_bytes: 448 << 20,
      ports: [5174],
      listeners: [{ address: '127.0.0.1', port: 5174 }],
      state: 'in_use',
      node: 'n-d-studio',
    }),
    thing(7, {
      id: 'n-d-studio/7.1',
      kind: 'simulator',
      name: 'Android emulator',
      folder: null,
      since: ago(3),
      memory_bytes: 1900 << 20,
      ports: [],
      state: 'in_use',
      agent: null,
      node: 'n-d-studio',
    }),
  ];
}

export function runningList(owner: object, agents: string[], at: Timestamp) {
  const stopped = gone.get(owner);
  return { things: things(agents, at).filter((t) => !stopped?.has(t.id)) };
}

export function runningStop(owner: object, at: Timestamp, ids: unknown) {
  if (!Array.isArray(ids) || !ids.length || ids.some((id) => typeof id !== 'string' || !id.includes('/'))) {
    throw invalidParams('ids is the ids of running.list to stop', 'ids');
  }
  const running = new Set(runningList(owner, [], at).things.map((t) => t.id));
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
