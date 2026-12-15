import { test } from 'node:test';
import assert from 'node:assert/strict';
import { accountWindows } from '#src/account-windows.ts';

const w = (used_pct: number) => ({ used_pct, resets_at: null, source: 'measured' });
const of = (...minutes: number[]) => minutes.map((m) => ({ window: '', minutes: m, pct: 0, effective: 0, source: '', reset: null }));
const said = (a: Parameters<typeof accountWindows>[0], windows?: Parameters<typeof accountWindows>[1]) =>
  accountWindows(a, windows).map((b) => (b.none ? `${b.name} none` : `${b.name} ${b.w?.used_pct ?? '-'}`));

test('an account’s windows are named by the lengths its vendor gives', () => {
  assert.deepEqual(said({ five_hour: w(41), weekly: w(62) }), ['5-hour 41', 'Week 62']);
  assert.deepEqual(said({ five_hour: w(41), weekly: w(62) }, of(300, 10080)), ['5-hour 41', 'Week 62']);
  assert.deepEqual(said({ five_hour: w(2), weekly: null }, of(1440)), ['Day 2', 'Week none']);
  assert.deepEqual(said({ five_hour: w(7), weekly: null }, of(10080)), ['5-hour none', 'Week 7']);
  assert.deepEqual(said({ five_hour: null, weekly: null }, of(0)), ['5-hour -', 'Week -']);
});
