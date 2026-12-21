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
  const { client, daemon } = setup({ daemon: { accounts: false } });
  await client.start();
  const before = await client.call('stats.outlook', { range: '24h' });
  assert.deepEqual(before.by_vendor, []);
  daemon.accounts.add({ name: 'rho', vendor: 'codex', plan: 'Pro 200' });
  const { by_vendor } = await client.call('stats.outlook', { range: '24h' });
  assert.deepEqual(
    by_vendor?.map((v) => v.vendor),
    ['codex'],
  );
  const { past, future, trace, readings, read_at } = by_vendor[0];
  assert.deepEqual({ past, future, trace, readings, read_at }, { past: [], future: [], trace: [], readings: [], read_at: null });
  client.close();
});

test('the Codex vendor outlook weighs each read account and follows the newest reading', async (t) => {
  const { client, daemon } = setup();
  t.after(() => client.close());
  applySeeds(daemon, 'usage-tools');
  const reset = new Date(Date.now() + 12 * 3_600_000).toISOString();
  daemon.accounts.add({
    name: 'sigma',
    vendor: 'codex',
    plan: 'Pro 100',
    age_s: 1,
    weekly: { used_pct: 90, resets_at: reset, source: 'measured' },
  });
  await client.start();
  const out = await client.call('stats.outlook', { range: '7d' });
  const codex = out.by_vendor!.find((v) => v.vendor === 'codex')!;
  const accounts = out.by_account!.filter((a) => a.vendor === 'codex');
  assert.deepEqual(
    accounts.map((a) => a.account),
    ['omega', 'sigma'],
  );
  assert.ok(accounts.every((a) => a.forecast));
  assert.equal(codex.budget.left_pct, 44);
  assert.equal(codex.past.at(-1)?.left_pct, 44);
  assert.equal(Date.parse(out.now) - Date.parse(codex.read_at!), 1000);
  assert.deepEqual(codex.readings.at(-1), { at: codex.read_at, left: 44 });
  assert.deepEqual(
    codex.trace.filter((p) => p.at === codex.read_at).map((p) => p.left),
    [53, 44],
  );
  const { weeks } = await client.call('daemon.status', {});
  assert.equal(weeks?.find((week) => week.vendor === 'codex')?.left_pct, 44);

  await client.call('setting.set', { account: 'sigma', key: 'plan_fee', value: 200, request_id: 'sigma-fee' });
  const weighted = await client.call('stats.outlook', { range: '7d' });
  const vendor = weighted.by_vendor!.find((v) => v.vendor === 'codex')!;
  assert.equal(vendor.past.at(-1)?.left_pct, 32.67);
  const [omega, sigma] = weighted.by_account!.filter((a) => a.vendor === 'codex');
  const afterReset = sigma.future.findIndex((point) => point.at >= reset);
  assert.ok(afterReset > 0);
  const expected = (omega.future[afterReset].week_left! + 2 * sigma.future[afterReset].week_left!) / 3;
  assert.deepEqual(vendor.future[afterReset], { at: sigma.future[afterReset].at, left_pct: Math.round(expected * 100) / 100 });
});
