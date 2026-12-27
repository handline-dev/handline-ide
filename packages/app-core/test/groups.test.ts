import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { WorkspaceGroup } from '@handline/client';
import { byGroup } from '#src/groups.ts';

const CORE = { id: 1, name: 'Core' };
const APP = { id: 2, name: 'App' };
type Row = { key: string; workspace: string; hired_from?: string; group?: number };
const row = (key: string, group?: number, over: Partial<Row> = {}): Row => ({ key, workspace: 'w1', ...(group && { group }), ...over });

const shown = (groups: WorkspaceGroup[] | undefined, agents: Row[]) =>
  byGroup({ groups }, agents).map((g) => `${g.group?.name ?? '-'}: ${g.agents.map((a) => a.key).join(' ')}`);

test('agents stand by group, those in none first, each group in the order given, a temp with its agent', () => {
  const agents = [row('ui', 2), row('lead'), row('db', 1), row('web', 2), row('ui-2', 2, { hired_from: 'ui' }), row('new', 9)];
  assert.deepEqual(shown([APP, CORE], agents), ['-: lead new', 'App: ui web ui-2', 'Core: db']);
  assert.deepEqual(shown([APP, CORE], [row('db', 1)]), ['Core: db']);
});

test('a workspace with no groups is one group, as it stood', () => {
  assert.deepEqual(shown(undefined, [row('b'), row('a')]), ['-: b a']);
  assert.deepEqual(byGroup(null, []), [{ group: null, agents: [] }]);
});
