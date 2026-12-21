import assert from 'node:assert/strict';
import { test } from 'node:test';
import { setup } from '#src/helpers.ts';
import { applySeeds } from '#src/seeds.ts';
import { RUNNER_NODE } from '#src/usage.ts';

test('login fixtures show a remote need, a pin, and Add account on separate Requests rows', async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, ['login-needs']);
  await client.start();
  const { turn } = await client.call('requests.view', {});
  const rows = turn.filter((row) => row.source === 'login');
  assert.deepEqual(
    rows.map(({ login_need, agents }) => [login_need?.vendor, login_need?.accounts, agents]),
    [
      ['claude', ['alpha', 'beta'], ['studio']],
      ['claude', ['beta'], ['studio.review']],
      ['codex', [], ['studio.notes']],
    ],
  );
  assert.equal((await client.call('agent.get', { agent: 'studio' })).needs_login?.machine, RUNNER_NODE);
  client.close();
});

test('the move fixture previews logins for both tools before the workspace moves', async () => {
  const { daemon, client } = setup();
  applySeeds(daemon, ['move-login-needs']);
  await client.start();
  const { needs } = await client.call('workspace.move.login_needs', { workspace: 'studio', machine: RUNNER_NODE });
  assert.deepEqual(
    needs.map((row) => [row.login_need.vendor, row.agent_count]),
    [
      ['claude', 1],
      ['codex', 1],
    ],
  );
  client.close();
});
