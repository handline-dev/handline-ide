import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type Event, type RpcError } from '@handline/client';
import { setup } from '#src/helpers.ts';

test('account.read_usage accepts a logged-in account, refuses one that needs a login or is STALLED (state), and an unknown one is not_found', async () => {
  const { client, daemon } = setup();
  await client.start();
  await client.call('account.add', { account: 'fresh', request_id: 'r0' });
  const ok = (await client.call('account.read_usage', { account: 'alpha', request_id: 'r1' })) as { accepted: boolean };
  assert.equal(ok.accepted, true);
  const out = (await client.call('account.read_usage', { account: 'fresh', request_id: 'r2' }).catch((e: RpcError) => e)) as RpcError;
  assert.equal((out.data as { gate?: string }).gate, 'state');
  daemon.accounts.stall('alpha', { reason: 'login expired', error: 'authentication_failed' });
  const stalled = (await client.call('account.read_usage', { account: 'alpha', request_id: 'r4' }).catch((e: RpcError) => e)) as RpcError;
  assert.equal((stalled.data as { gate?: string }).gate, 'state');
  const missing = (await client.call('account.read_usage', { account: 'nope', request_id: 'r3' }).catch((e: RpcError) => e)) as RpcError;
  assert.equal((missing.data as { code?: string }).code, 'not_found');
  client.close();
});

test('setting.set paused at an account lists the account paused, with no new agent and not picked, and resuming lists it again', async () => {
  const { client, daemon } = setup();
  await client.start();
  const row = () => daemon.accounts.list().accounts.find((a) => a.name === 'alpha')!;
  await client.call('setting.set', { account: 'alpha', key: 'paused', value: true, request_id: 'p1' });
  assert.equal(row().paused, true);
  assert.equal(row().not_picked?.kind, 'paused');
  await client.call('setting.set', { account: 'alpha', key: 'paused', value: false, request_id: 'p2' });
  assert.equal(row().paused, false);
  assert.notEqual(row().not_picked?.kind, 'paused');
  client.close();
});

test('a move in an account usage is an account.changed with the usage fields and no email', async () => {
  const { client, daemon } = setup();
  await client.start();
  const seen: Event[] = [];
  client.onEvent((e) => e.topic === 'accounts' && seen.push(e));
  await client.subscribe(['accounts']);
  daemon.accounts.usageMoved('alpha', {
    five_hour: { used_pct: 93, resets_at: daemon.accounts.list().accounts[0].five_hour!.resets_at, source: 'measured' },
    assignable: false,
    assign_reason: '5h 93% at last reading',
  });
  await client.call('accounts.list', {}); // the event goes out before this reply
  assert.equal(seen.length, 1);
  const a = seen[0].data as Record<string, unknown>;
  assert.equal(a.name, 'alpha');
  assert.equal((a.five_hour as { used_pct: number }).used_pct, 93);
  assert.equal(a.assignable, false);
  assert.equal(a.plan, 'Pro');
  assert.equal(typeof a.agents_running, 'number');
  assert.equal('email' in a, false);
  assert.equal(daemon.accounts.list().accounts.find((x) => x.name === 'alpha')?.assignable, false);
  client.close();
});

test('a weekly reading that falls under a kept reset time is paced from then, as is the next one of that week', async () => {
  const { daemon } = setup();
  const row = () => daemon.accounts.list().accounts.find((a) => a.name === 'alpha')!;
  const resets_at = row().weekly!.resets_at;
  const read = (used_pct: number) => daemon.accounts.usageMoved('alpha', { weekly: { used_pct, resets_at, source: 'measured' } });
  read(0);
  const started = row().weekly!.started_at;
  assert.ok(started);
  assert.deepEqual([row().pace!.line_pct, row().pace!.state], [0, 'behind']);
  read(3);
  assert.equal(row().weekly!.started_at, started);
  assert.deepEqual([row().pace!.used_pct, row().pace!.state], [3, 'ahead']);
});

test('setting.set of an account cycle_end turns the month cycle on, and its reset turns it off with no last day', async () => {
  const { client, daemon } = setup();
  await client.start();
  const cycle = () => daemon.accounts.list().accounts.find((a) => a.name === 'alpha')!.cycle;
  await client.call('setting.set', { account: 'alpha', key: 'cycle_end', value: '2026-12-20', request_id: 'c1' });
  assert.deepEqual(cycle(), { on: true, end: '2026-12-20', end_is_default: false });
  await client.call('setting.set', { account: 'alpha', key: 'cycle_end', reset: true, request_id: 'c2' });
  assert.deepEqual(cycle(), { on: false, end: null, end_is_default: true });
  client.close();
});

test('setting.set at an account refuses a value Go refuses as bad_request, and keeps a plan fee until its reset', async () => {
  const { client, daemon } = setup();
  await client.start();
  const bad = [
    ['label', 'x'.repeat(41)],
    ['label', 'two\nlines'],
    ['cycle_end', '2026-02-30'],
    ['cycle_end', 'soon'],
    ['plan_fee', -1],
    ['plan_fee', 100_001],
    ['paused', 'yes'],
  ] as const;
  for (const [key, value] of bad) {
    const out = (await client
      .call('setting.set', { account: 'alpha', key, value, request_id: `b-${key}-${String(value)}` })
      .catch((e: RpcError) => e)) as RpcError;
    assert.equal((out.data as { code?: string }).code, 'bad_request', `${key}=${String(value)}`);
  }
  await client.call('setting.set', { account: 'alpha', key: 'plan_fee', value: 20.5, request_id: 'f1' });
  assert.equal(daemon.accounts.planFee('alpha'), 20.5);
  const outlook = await client.call('stats.outlook', { range: '7d' });
  assert.equal(
    outlook.by_vendor?.find((vendor) => vendor.vendor === 'claude')?.budget.accounts.find((a) => a.account === 'alpha')?.fee_usd,
    20.5,
  );
  await client.call('setting.set', { account: 'alpha', key: 'plan_fee', reset: true, request_id: 'f2' });
  assert.equal(daemon.accounts.planFee('alpha'), null);
  client.close();
});
