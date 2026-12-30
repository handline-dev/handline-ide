import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  accountLabel,
  labelSwitch,
  moveSteps,
  roomRow,
  stepWaited,
  switchWords,
  waitLine,
  moveChoices,
  roomLeft,
} from '#src/account-switch.ts';

const w = (used_pct: number, resets_at: string | null = '2026-11-10T21:30:00Z') => ({ used_pct, resets_at, source: 'measured' });

const NOW = Date.parse('2026-11-10T20:00:00Z');

test('room is the tighter window, with its reset when nearly out', () => {
  const rows = [
    { name: 'theta', five_hour: w(92), weekly: w(40) },
    { name: 'gamma', five_hour: w(30), weekly: w(80) },
  ].map((a) => roomRow(a, 'gamma', NOW));
  assert.deepEqual(
    rows.map((r) => [r.room, r.tight, r.current]),
    [
      [8, 'five', false],
      [20, 'week', true],
    ],
  );
  assert.match(rows[0].resets!, /^resets /);
});

test('a window that has ended has no room to tell, and of two spent ones the later reset holds the account', () => {
  const ended = '2026-11-10T19:00:00Z';
  const later = '2026-11-14T09:00:00Z';
  const row = (five_hour: ReturnType<typeof w> | null, weekly: ReturnType<typeof w> | null, age_s?: number) => {
    const r = roomRow({ name: 'a', five_hour, weekly, age_s }, '', NOW);
    return [r.room, r.tight, r.resetsAt];
  };
  assert.deepEqual(row(w(100, ended), w(40, later)), [60, 'week', later]);
  assert.deepEqual(row(w(100, ended), null), [null, null, null]);
  assert.deepEqual(row(w(100), w(100, later)), [0, 'week', later]);
  assert.deepEqual(row(w(100, later), w(100)), [0, 'five', later]);
  assert.deepEqual(row(null, null, 0).slice(0, 1), [100]);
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

test('says no room for a window that has ended or is not there', () => {
  assert.equal(roomLeft(w(62), 0, NOW), 38);
  assert.equal(roomLeft(w(62), 0, Date.parse('2026-11-10T22:00:00Z')), null);
  assert.equal(roomLeft(null, 0, NOW), null);
});
