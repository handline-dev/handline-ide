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

test('move login needs intersect the effective accounts rule with an agent pin', async (t) => {
  const { daemon, client } = setup();
  applySeeds(daemon, ['move-login-needs']);
  const claude = daemon.sessions.get('studio')!;
  await client.start();
  t.after(() => client.close());
  const setAccounts = (value: string[] | null, workspace?: string) =>
    client.call('workspace.rule.set', { workspace, key: 'accounts', value, request_id: JSON.stringify([workspace, value]) });
  const choices = async () => {
    const { needs } = await client.call('workspace.move.login_needs', { workspace: 'studio', machine: RUNNER_NODE });
    return needs.map(({ login_need }) => [login_need.vendor, login_need.accounts]);
  };

  await setAccounts(['sigma']);
  assert.deepEqual(await choices(), [['codex', ['sigma']]]);

  await setAccounts(['alpha', 'beta'], 'studio');
  assert.deepEqual(await choices(), [['claude', ['alpha', 'beta']]]);
  claude.settings.account = 'beta';
  assert.deepEqual(await choices(), [['claude', ['beta']]]);

  await setAccounts(['alpha'], 'studio');
  assert.deepEqual(await choices(), []);

  await setAccounts([], 'studio');
  assert.deepEqual(await choices(), [
    ['claude', ['beta']],
    ['codex', ['sigma']],
  ]);

  await setAccounts(null, 'studio');
  assert.deepEqual(await choices(), [['codex', ['sigma']]]);
});
