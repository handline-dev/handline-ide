import { test } from 'node:test';
import assert from 'node:assert/strict';
import { setup } from '#src/helpers.ts';
import { applySeeds } from '#src/seeds.ts';

test("stats.outlook's by_vendor keeps the Claude pair and the Codex accounts apart, one never read in no line", async () => {
  const { client, daemon } = setup();
  applySeeds(daemon, 'usage-tools');
  await client.start();
  const out = await client.call('stats.outlook', { range: '7d' });
  const [claude, codex] = out.by_vendor ?? [];
  assert.deepEqual(
    out.by_vendor?.map((v) => [v.vendor, v.budget.accounts.map((a) => a.account)]),
    [
      ['claude', ['alpha', 'beta']],
      ['codex', ['omega', 'rho']],
    ],
  );
  assert.equal(claude.past.at(-1)?.left_pct, claude.budget.left_pct);
  assert.equal(codex.past.at(-1)?.left_pct, 78);
  assert.equal(codex.budget.week_usd, 23.08, 'the account never read counts in no total');
  assert.deepEqual(codex.budget.accounts[1], {
    ...{ account: 'rho', plan: null, fee_usd: 0, week_usd: 0, used_pct: null, spent_usd: null, left_usd: null },
    ...{ five_hour: false, extra: null, read_at: null },
  });
  assert.equal(codex.readings.at(-1)?.at, codex.read_at);
  assert.equal(Date.parse(out.now) - Date.parse(codex.read_at!), 2 * 3_600_000);
  assert.deepEqual(
    out.by_account?.map((a) => [a.account, a.vendor]),
    [
      ['alpha', 'claude'],
      ['beta', 'claude'],
      ['omega', 'codex'],
    ],
  );
  const { weeks } = await client.call('daemon.status', {});
  assert.deepEqual(
    weeks?.map((w) => [w.vendor, w.left_pct]),
    [
      ['claude', claude.budget.left_pct],
      ['codex', 78],
    ],
  );
  client.close();
});

test('a tool whose accounts were never read is listed, empty', async () => {
  const { client, daemon } = setup();
  daemon.accounts.add({ name: 'rho', vendor: 'codex' });
  await client.start();
  const { by_vendor } = await client.call('stats.outlook', { range: '24h' });
  const { past, future, readings, read_at } = by_vendor![1];
  assert.deepEqual({ past, future, readings, read_at }, { past: [], future: [], readings: [], read_at: null });
  client.close();
});
