import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  accountLabel,
  labelSwitch,
  moveSteps,
  roomRows,
  stepWaited,
  switchWords,
  waitLine,
  moveChoices,
  spareAccount,
} from '#src/account-switch.ts';

const w = (used_pct: number, resets_at: string | null = '2026-11-10T21:30:00Z') => ({ used_pct, resets_at, source: 'measured' });

test('room is the tighter window; the most room first, the current account last', () => {
  const rows = roomRows(
    [
      { name: 'alpha', five_hour: w(100), weekly: w(45) },
      { name: 'theta', five_hour: w(92), weekly: w(40) },
      { name: 'gamma', five_hour: w(30), weekly: w(80) },
      { name: 'beta', five_hour: w(65), weekly: w(20) },
    ],
    'alpha',
  );
  assert.deepEqual(
    rows.map((r) => [r.name, r.room, r.tight]),
    [
      ['beta', 35, 'five'],
      ['gamma', 20, 'week'],
      ['theta', 8, 'five'],
      ['alpha', 0, 'five'],
    ],
  );
  assert.equal(rows[0].resets, null);
  assert.match(rows[2].resets!, /^resets /);
});

test('the offered account leads; an account with no reading comes after those read', () => {
  const rows = roomRows(
    [
      { name: 'new', five_hour: null, weekly: null },
      { name: 'gamma', five_hour: w(10), weekly: w(10) },
      { name: 'beta', five_hour: w(88), weekly: w(10) },
    ],
    'alpha',
    'beta',
  );
  assert.deepEqual(
    rows.map((r) => [r.name, r.room]),
    [
      ['beta', 12],
      ['gamma', 90],
      ['new', null],
    ],
  );
});

test('the box is locked while saving, switching and starting, not while waiting', () => {
  assert.equal(switchWords({ phase: 'saving', to: null }), 'Preparing to change accounts…');
  assert.equal(switchWords({ phase: 'saving', to: null, waits: 'the turn to end' }), 'Preparing to change accounts… · after this turn');
  assert.equal(
    switchWords({ phase: 'saving', to: null, waits: 'its handoff note' }),
    'Preparing to change accounts… · after its handoff note',
  );
  assert.equal(
    switchWords({ phase: 'saving', to: null, waits: 'background: shell: vite dev' }),
    'Preparing to change accounts… · after shell: vite dev ends',
  );
  assert.equal(switchWords({ phase: 'switching', to: 'beta' }), 'Switching to beta…');
  assert.equal(switchWords({ phase: 'starting', to: 'beta' }), 'Starting on beta…');
  assert.equal(switchWords({ phase: 'waiting', to: null }), null);
});

test("a move's three steps: the phase's step is now, those before done, those after next", () => {
  const m = moveSteps({ phase: 'switching', from: 'alpha', to: 'sigma' })!;
  assert.equal(m.title, 'Moving to sigma');
  assert.equal(m.at, 1);
  assert.deepEqual(
    m.steps.map((s) => `${s.state}:${s.name}`),
    ['done:Finish turn', 'now:Close on alpha', 'next:Start on sigma'],
  );
  assert.equal(moveSteps({ phase: 'saving', from: 'alpha', to: null, waits: 'the turn to end' })!.steps[0].name, 'Finish this turn');
  assert.equal(moveSteps({ phase: 'saving', from: 'alpha', to: null, waits: 'its handoff note' })!.steps[0].name, 'Write the handoff note');
  assert.equal(moveSteps({ phase: 'waiting', from: 'alpha', to: null }), null);
});

test('a move held on background work names the job and how long it has waited, and can be moved now', () => {
  const m = moveSteps({ phase: 'saving', from: 'alpha', to: null, waits: 'background: xcodebuild test' })!;
  const now = Date.parse('2026-11-28T03:34:20Z');
  assert.equal(`${m.steps[m.at].name} · ${stepWaited('2026-11-28T03:00:00Z', now)}`, 'Wait for xcodebuild test to end · 34m');
  assert.equal(m.background, true);
  assert.equal(m.title, 'Moves when its running command ends');
  const named = moveSteps({ phase: 'saving', from: 'alpha', to: 'sigma', waits: 'background: xcodebuild test' })!;
  assert.equal(named.title, 'Moves to sigma when its running command ends');
  assert.equal(moveSteps({ phase: 'saving', from: 'alpha', to: null, waits: 'the turn to end' })!.background, false);
  assert.equal(stepWaited('2026-11-28T03:34:08Z', now), '12s');
});

test('the wait line counts down to the reset, a minute at least', () => {
  const now = Date.parse('2026-11-25T13:54:00Z');
  assert.equal(waitLine('alpha', '2026-11-25T13:59:00Z', now), 'alpha resets · 5m left');
  assert.equal(waitLine('alpha', '2026-11-25T13:54:10Z', now), 'alpha resets · 1m left');
  assert.equal(waitLine('alpha', null, now), 'alpha resets');
});

test('accountLabel names an account by its label, by its key when it has none or is not listed', () => {
  const list = [{ name: 'account1', label: 'eha' }, { name: 'alpha', label: '' }, { name: 'beta' }];
  assert.equal(accountLabel(list, 'account1'), 'eha');
  assert.equal(accountLabel(list, 'alpha'), 'alpha');
  assert.equal(accountLabel(list, 'beta'), 'beta');
  assert.equal(accountLabel(list, 'gone'), 'gone');
  assert.equal(accountLabel(undefined, 'account1'), 'account1');
});

test('labelSwitch names both ends of a switch, and keeps a missing target missing', () => {
  const label = (n: string) =>
    accountLabel(
      [
        { name: 'account1', label: 'eha' },
        { name: 'account-2', label: 'piotee' },
      ],
      n,
    );
  const s = labelSwitch({ phase: 'switching' as const, from: 'account1', to: 'account-2' }, label);
  assert.deepEqual([s.from, s.to, s.phase], ['eha', 'piotee', 'switching']);
  assert.equal(labelSwitch({ from: 'account1', to: null }, label).to, null);
  assert.equal(switchWords(s), 'Switching to piotee…');
});

test("accounts to move to: the agent's tool first, logged out ones last and only when a login can reach them", () => {
  const accounts = [
    { name: 'codex', vendor: 'codex', out: false, mine: true },
    { name: 'theirs', vendor: 'claude', out: true, mine: false },
    { name: 'mine', vendor: 'claude', out: true, mine: true },
    { name: 'here', vendor: 'claude', out: false, mine: true },
    { name: 'on', vendor: 'claude', out: false, mine: true },
  ];
  const got = moveChoices(accounts, 'on', { missing: (a) => a.out, loginable: (a) => a.mine });
  assert.deepEqual(
    got.listed.map((a) => a.name),
    ['on', 'codex', 'here', 'mine'],
  );
  assert.deepEqual(got.tools, ['claude', 'codex']);
  assert.equal(got.vendor, 'claude');
});

test('no spare account for an agent with no switch under way', () => {
  assert.equal(spareAccount({ account_switch: null, needs_you: null }, []), undefined);
});
