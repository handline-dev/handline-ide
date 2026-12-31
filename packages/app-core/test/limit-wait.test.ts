import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { AgentView } from '@handline/client';
import { accountRoom, limitLine, switchRows } from '#src/limit-wait.ts';
import { clockOrDay } from '#src/time.ts';

type LimitContext = Parameters<typeof limitLine>[1];
type LimitWait = NonNullable<AgentView['limit_wait']>;

const since = '2026-01-01T00:00:00Z';
const w = (used_pct: number) => ({ used_pct, resets_at: '2026-11-10T21:30:00Z', source: 'measured' });
const c: LimitContext = { account: (n) => n, vendorOf: (n) => (n === 'omega' ? 'codex' : 'claude'), clock: () => '14:00' };
const wait = (over: Partial<LimitWait> = {}): LimitWait => ({
  account: 'alpha',
  since,
  until: since,
  accounts: [],
  other_tools: [],
  first_reset: null,
  ...over,
});
const first_reset = { account: 'beta', until: since };

test('an account with room is switched to; else the line says every account only when the daemon does', () => {
  assert.deepEqual(limitLine(wait({ accounts: ['beta'], other_tools: ['omega'] }), c), {
    subject: 'alpha is at its limit',
    reason: 'resets 14:00',
    action: 'switch',
  });
  assert.deepEqual(limitLine(wait({ first_reset }), c), {
    subject: 'Every Claude account is at its limit',
    reason: 'beta resets 14:00',
    action: 'accounts',
  });
  assert.equal(limitLine(wait({ first_reset, other_tools: ['omega'] }), c).action, 'switch_tool');
  assert.deepEqual(limitLine(wait({ until: null }), c), {
    subject: 'alpha is at its limit',
    reason: null,
    action: null,
  });
  assert.equal(limitLine(wait({ other_tools: ['omega'] }), c).action, 'switch_tool');
});

test('the switch menu rows are the accounts a switch takes in their order, other tools rows after its own, then the one waited on', () => {
  const account = (name: string, used: number) => ({ name, five_hour: w(used), weekly: null });
  const rows = switchRows(
    [account('alpha', 100), account('beta', 80), account('delta', 10), account('gamma', 0)],
    wait({ accounts: ['beta', 'delta'], other_tools: ['gamma'] }),
    Date.parse('2026-11-10T20:00:00Z'),
  );
  assert.deepEqual(
    rows.map((r) => [r.name, r.room, r.current]),
    [
      ['beta', 20, false],
      ['delta', 90, false],
      ['gamma', 100, false],
      ['alpha', 0, true],
    ],
  );
});

test('an account shows its room, or its reset once it has none or an agent waits on it', () => {
  const now = Date.parse('2026-11-10T20:00:00Z');
  const a = (used: number) => ({ name: 'alpha', five_hour: w(used), weekly: { ...w(10), resets_at: '2026-11-14T09:00:00Z' } });
  assert.deepEqual(accountRoom(a(62), null, now), { words: '38% left', low: false });
  assert.deepEqual(accountRoom(a(86), null, now), { words: '14% left', low: true });
  assert.deepEqual(accountRoom(a(100), null, now), { words: `resets ${clockOrDay('2026-11-10T21:30:00Z')}`, low: false });
  assert.deepEqual(accountRoom(a(62), wait(), now), { words: `resets ${clockOrDay(since)}`, low: false });
  assert.equal(accountRoom(a(62), wait({ until: null }), now), null);
  assert.deepEqual(accountRoom(a(62), wait({ account: 'beta' }), now), { words: '38% left', low: false });
  assert.equal(accountRoom({ name: 'alpha', five_hour: null, weekly: null }, null, now), null);
});
