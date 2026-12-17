import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { WorkspaceTeam } from '@handline/client';
import { byTeam } from '#src/teams.ts';

const CORE = { id: 1, name: 'Core' };
const APP = { id: 2, name: 'App' };
type Row = { key: string; workspace: string; hired_from?: string; team?: number };
const row = (key: string, team?: number, over: Partial<Row> = {}): Row => ({ key, workspace: 'w1', ...(team && { team }), ...over });

const shown = (teams: WorkspaceTeam[] | undefined, agents: Row[]) =>
  byTeam({ teams }, agents).map((g) => `${g.team?.name ?? '-'}: ${g.agents.map((a) => a.key).join(' ')}`);

test('agents stand by team, those in none first, each group in the order given, a temp with its agent', () => {
  const agents = [row('ui', 2), row('lead'), row('db', 1), row('web', 2), row('ui-2', 2, { hired_from: 'ui' }), row('new', 9)];
  assert.deepEqual(shown([APP, CORE], agents), ['-: lead new', 'App: ui web ui-2', 'Core: db']);
  assert.deepEqual(shown([APP, CORE], [row('db', 1)]), ['Core: db']);
});

test('a workspace with no teams is one group, as it stood', () => {
  assert.deepEqual(shown(undefined, [row('b'), row('a')]), ['-: b a']);
  assert.deepEqual(byTeam(null, []), [{ team: null, agents: [] }]);
});
