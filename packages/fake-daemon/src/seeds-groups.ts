// A workspace whose agents are grouped in groups, beside the others, which have none.
import type { FakeDaemon } from '#src/daemon.ts';
import { AGENTS } from '#src/fixtures.ts';
import { identOf } from '#src/names.ts';
import { newSession } from '#src/session.ts';

/** The workspace, also the name of its lead's key; an agent's key is it, a dot and its name. */
const CREW = 'crew';
/** In no group, its lead beside them; then each group. */
const SHARED = ['architect', 'research', 'lander'];
const GROUPS: [string, string[]][] = [
  ['Core', ['daemon-core', 'daemon-tasks', 'audit-daemon']],
  ['App', ['designer', 'ui', 'client', 'town', 'pixel']],
  ['Business', ['cpo', 'legal']],
];

export const GROUP_SEEDS: Record<string, (d: FakeDaemon) => void> = {
  /** Fourteen agents, four in no group and the rest in Core, App and Business; ui has a temp beside it. */
  groups: (d) => {
    const base = AGENTS.find((a) => a.name.endsWith('.auditor'))!;
    const at = new Date().toISOString();
    const add = (name: string, over: object = {}) =>
      void d.sessions.set(name, newSession({ ...base, name, state: 'idle', wall: false, task: null, view: {}, ...over }, at));
    const key = (name: string) => `${CREW}.${name}`;
    add(CREW, { role: 'lead' });
    for (const name of [...SHARED, ...GROUPS.flatMap(([, names]) => names)]) add(key(name), { role: name });
    const ws = identOf(CREW).workspace;
    add(key('ui-2'), { state: 'running', view: { hired_from: key('ui'), name: 'ui-2' } });
    for (const [name, agents] of GROUPS) d.groups.change({ ws, op: { op: 'make', name, agents: agents.map(key) }, by: CREW });
  },
};
