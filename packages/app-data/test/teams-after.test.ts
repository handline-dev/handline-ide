import { expect, it } from 'vitest';
import { byTeam } from '@handline/app-core/shared';
import type { TeamOp, WorkspaceTeam } from '@handline/client';
import { teamsAfter } from '#src/teams-after.ts';

const CORE = { id: 1, name: 'Core' };
const APP = { id: 2, name: 'App' };
type Row = { key: string; workspace: string; hired_from?: string; team?: number };
const row = (key: string, team?: number, over: Partial<Row> = {}): Row => ({ key, workspace: 'w1', ...(team && { team }), ...over });

const shown = (teams: WorkspaceTeam[] | undefined, agents: Row[]) =>
  byTeam({ teams }, agents).map((g) => `${g.team?.name ?? '-'}: ${g.agents.map((a) => a.key).join(' ')}`);

const AGENTS = [
  row('lead'),
  row('db', 1),
  row('ui', 2),
  row('ui-2', 2, { hired_from: 'ui' }),
  row('web', 2),
  row('far', undefined, { workspace: 'w2' }),
];
const after = (op: TeamOp) => {
  const workspaces: { key: string; teams?: WorkspaceTeam[] }[] = [{ key: 'w1', teams: [CORE, APP] }, { key: 'w2' }];
  const r = teamsAfter({ workspaces, agents: AGENTS, workspace: 'w1', op, made: -5 });
  expect(r.workspaces[1]).toEqual({ key: 'w2' });
  return shown(
    r.workspaces[0].teams,
    r.agents.filter((a) => a.workspace === 'w1'),
  );
};

it('each change leaves the teams as the daemon would', () => {
  expect(after({ op: 'make', name: ' New  team ', agents: ['lead', 'ui'] })).toEqual(['Core: db', 'App: web', 'New team: lead ui ui-2']);
  expect(after({ op: 'move', agent: 'ui', team: 1 })).toEqual(['-: lead', 'Core: db ui ui-2', 'App: web']);
  expect(after({ op: 'move', agent: 'db', team: null })).toEqual(['-: lead db', 'App: ui ui-2 web']); // Core goes with its last agent
  expect(after({ op: 'rename', team: 2, name: 'Apps' })).toEqual(['-: lead', 'Core: db', 'Apps: ui ui-2 web']);
  expect(after({ op: 'remove', team: 2 })).toEqual(['-: lead ui ui-2 web', 'Core: db']);
  expect(after({ op: 'reorder', teams: [2, 1] })).toEqual(['-: lead', 'App: ui ui-2 web', 'Core: db']);
});
