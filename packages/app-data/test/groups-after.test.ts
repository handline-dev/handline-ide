import { expect, it } from 'vitest';
import { byGroup } from '@handline/app-core/shared';
import type { GroupOp, WorkspaceGroup } from '@handline/client';
import { groupsAfter } from '#src/groups-after.ts';

const CORE = { id: 1, name: 'Core' };
const APP = { id: 2, name: 'App' };
type Row = { key: string; workspace: string; hired_from?: string; group?: number };
const row = (key: string, group?: number, over: Partial<Row> = {}): Row => ({ key, workspace: 'w1', ...(group && { group }), ...over });

const shown = (groups: WorkspaceGroup[] | undefined, agents: Row[]) =>
  byGroup({ groups }, agents).map((g) => `${g.group?.name ?? '-'}: ${g.agents.map((a) => a.key).join(' ')}`);

const AGENTS = [
  row('lead'),
  row('db', 1),
  row('ui', 2),
  row('ui-2', 2, { hired_from: 'ui' }),
  row('web', 2),
  row('far', undefined, { workspace: 'w2' }),
];
const after = (op: GroupOp) => {
  const workspaces: { key: string; groups?: WorkspaceGroup[] }[] = [{ key: 'w1', groups: [CORE, APP] }, { key: 'w2' }];
  const r = groupsAfter({ workspaces, agents: AGENTS, workspace: 'w1', op, made: -5 });
  expect(r.workspaces[1]).toEqual({ key: 'w2' });
  return shown(
    r.workspaces[0].groups,
    r.agents.filter((a) => a.workspace === 'w1'),
  );
};

it('each change leaves the groups as the daemon would', () => {
  expect(after({ op: 'make', name: ' New  group ', agents: ['lead', 'ui'] })).toEqual(['Core: db', 'App: web', 'New group: lead ui ui-2']);
  expect(after({ op: 'move', agent: 'ui', group: 1 })).toEqual(['-: lead', 'Core: db ui ui-2', 'App: web']);
  expect(after({ op: 'move', agent: 'db', group: null })).toEqual(['-: lead db', 'App: ui ui-2 web']); // Core goes with its last agent
  expect(after({ op: 'rename', group: 2, name: 'Apps' })).toEqual(['-: lead', 'Core: db', 'Apps: ui ui-2 web']);
  expect(after({ op: 'remove', group: 2 })).toEqual(['-: lead ui ui-2 web', 'Core: db']);
  expect(after({ op: 'reorder', groups: [2, 1] })).toEqual(['-: lead', 'App: ui ui-2 web', 'Core: db']);
});
