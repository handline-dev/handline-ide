import { test } from 'node:test';
import assert from 'node:assert/strict';
import { setup, until } from '#src/helpers.ts';

test('a start that fails after the agent was registered is kept on the agent with why, and a retry that starts it says done', async (t) => {
  const { client, daemon } = setup();
  t.after(() => client.close());
  await client.start();
  daemon.work.failStart.set('garden', 'could not start the lead');
  await client.call('workspace.create', { name: 'garden', folders: ['~/Documents/notes'] });
  await until(() => daemon.work.workspaceStartFailed('garden'), 'registered lead start failure');
  const lead = async () => (await client.call('agents.list', {})).agents.find((a) => a.key === 'garden');
  const failed = (await lead())?.last_action;
  assert.deepEqual([failed?.kind, failed?.state, failed?.said], ['agent_start', 'failed', 'could not start the lead']);
  daemon.work.failStart.delete('garden');
  await client.call('workspace.create', { name: 'garden', account: 'unregistered' });
  await until(() => daemon.sessions.get('garden')?.state === 'idle', 'retried lead started');
  assert.equal((await lead())?.last_action?.state, 'done');
});
