import { test } from 'node:test';
import assert from 'node:assert/strict';
import { setup } from '#src/helpers.ts';
import { applySeeds } from '#src/seeds.ts';

test("an account's week is short exactly when stats.outlook's by_account guesses it runs out before its reset", async () => {
  const { client, daemon } = setup();
  applySeeds(daemon, 'usage-stale');
  await client.start();
  const { accounts } = await client.call('accounts.list', {});
  const { by_account } = await client.call('stats.outlook', { range: '24h' });
  const runsOut = new Map((by_account ?? []).map((a) => [a.account, a.week_runs_out_at]));
  assert.equal(accounts.find((a) => a.name === 'kappa')?.weekly?.outlook, 'short');
  assert.equal(accounts.find((a) => a.name === 'alpha')?.weekly?.outlook, 'ok');
  for (const a of accounts.filter((x) => runsOut.has(x.name) && x.weekly))
    assert.equal(a.weekly?.outlook === 'short', runsOut.get(a.name) != null, a.name);
  client.close();
});

test("week_short is stats.outlook's future reaching nothing left: not at the seeded fees, and once alpha's reset refills nothing", async () => {
  const { client } = setup();
  await client.start();
  const reachesNone = async () => (await client.call('stats.outlook', { range: '24h' })).future.some((p) => p.left_pct === 0);
  assert.equal(await reachesNone(), false);
  assert.equal((await client.call('daemon.status', {})).week_short, false);
  await client.call('setting.set', { account: 'alpha', key: 'plan_fee', value: 0, request_id: 'f1' });
  assert.equal(await reachesNone(), true);
  assert.equal((await client.call('daemon.status', {})).week_short, true);
  client.close();
});
