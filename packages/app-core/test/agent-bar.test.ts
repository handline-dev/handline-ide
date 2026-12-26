import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { AgentView } from '@handline/client';
import { agentBarOf, footShownOf, type AgentBar, type BarContext } from '#src/agent-bar.ts';

const since = '2026-01-01T00:00:00Z';
const ctx: BarContext = {
  name: 'lead',
  account: (n) => n,
  tool: (v) => v,
  loginExpired: false,
  spare: null,
  device: 'Mac mini',
  workspace: 'shop',
  pausedTitle: 'Fix login',
  dismissedMove: null,
  clock: () => '14:00',
  ago: () => '2 min ago',
};
const view = (over: Partial<AgentView>): AgentView => ({ key: 'a1', name: 'lead', state: 'idle', ...over }) as AgentView;
const need = (kind: string, over = {}) => ({ kind, since, title: 't', text: 'Why.', source: 'daemon', ...over }) as AgentView['needs_you'];
const kind = (a: AgentView, over: Partial<BarContext> = {}) => agentBarOf(a, { ...ctx, ...over })?.kind ?? null;

test('nothing stops or holds a working agent', () => {
  assert.equal(kind(view({})), null);
});

test('a failed start is a stop with Try again and the daemon words', () => {
  const b = agentBarOf(view({ state: 'stalled', needs_you: need('start_failed', { text: "Couldn't start: exited with code 1." }) }), ctx);
  assert.deepEqual([b?.tone, b?.subject, b?.reason, b?.actions], ['stop', "lead didn't start", 'exited with code 1', ['retry']]);
});

test('a start-up dialog has no button; no account to run it goes to Accounts', () => {
  assert.deepEqual(agentBarOf(view({ state: 'stalled', needs_you: need('trust') }), ctx)?.actions, []);
  assert.deepEqual(agentBarOf(view({ state: 'stalled', needs_you: need('credits') }), ctx)?.actions, ['accounts']);
});

test('a try under way is busy and replaces the stop', () => {
  const status = { state: 'starting', reason: 'retry', text: 'Starting again · try 2 of 3.', until: null, since, tasks: [] };
  const b = agentBarOf(view({ status, needs_you: need('start_failed') }), ctx);
  assert.deepEqual([b?.tone, b?.reason, b?.actions], ['busy', 'try 2 of 3', []]);
});

test('a stop comes before a wait', () => {
  const waiting = { cause: 'usage', from: 'work', phase: 'waiting', to: null, until: since, since } as const;
  const a = view({ account_switch: waiting, seat_wait: 'machine_off', needs_login: { machine: 'n', vendor: 'claude', accounts: ['x'] } });
  assert.equal(kind(a), 'login');
  assert.equal(kind({ ...a, needs_login: null }), 'seat_machine');
});

test('the waits in their order: seat, pending move, limit, silent machine', () => {
  const pending = { to: 'personal', since, phase: 'scheduled' } as const;
  const waiting = { cause: 'usage', from: 'work', phase: 'waiting', to: null, until: since, since } as const;
  const held = { node: 'n', machine: 'Mac mini', silent_since: 5 };
  const a = view({ pending_move: pending, account_switch: waiting, held_on: held });
  assert.equal(kind(a), 'pending_move');
  assert.deepEqual(agentBarOf(a, ctx)?.actions, ['move_now', 'cancel_move']);
  assert.equal(kind({ ...a, pending_move: null }), 'limit');
  assert.equal(kind({ ...a, pending_move: null, account_switch: null }), 'machine_silent');
  assert.deepEqual(agentBarOf({ ...a, pending_move: null }, { ...ctx, spare: { account: 'p', room: 60 } })?.actions, ['switch']);
});

test('an expired login is a stop with Log in', () => {
  assert.equal(kind(view({ state: 'error' }), { loginExpired: true }), 'login_expired');
});

test('a move that did not run is an amber bar with Use account, until a limit wait or a pending move takes the place', () => {
  const failed = { to: 'gamma', reason: 'gamma is at its usage limit.', at: since };
  const b = agentBarOf(view({ move_failed: failed }), { ...ctx, spare: { account: 'p', room: 60 } });
  assert.deepEqual(
    [b?.tone, b?.subject, b?.reason, b?.actions],
    ['wait', 'Did not move to gamma', 'gamma is at its usage limit', ['switch', 'dismiss_move']],
  );
  const pending = { to: 'personal', since, phase: 'scheduled' } as const;
  assert.equal(kind(view({ move_failed: failed, pending_move: pending })), 'pending_move');
});

test('a dismissed failed move shows no bar', () => {
  assert.equal(kind(view({ move_failed: { to: 'gamma', reason: 'r', at: since } }), { dismissedMove: since }), null);
});

test('a pause is a wait bar naming its first task, with Run this one and Resume all', () => {
  const status = { state: 'idle', reason: 'paused', text: '', until: null, since, tasks: [12, 13, 14] };
  const b = agentBarOf(view({ status }), ctx);
  assert.deepEqual(
    [b?.tone, b?.kind, b?.subject, b?.reason, b?.task, b?.actions],
    [
      'wait',
      'paused',
      'lead paused',
      'T12 Fix login and 2 more', // local-ref-ok
      12,
      ['run_one', 'resume_all'],
    ],
  );
});

test('the slot shows one thing: a stop, then requests to the person, then a wait, then the turn row', () => {
  const of = (tone: AgentBar['tone'] | null) => ({ tone }) as AgentBar;
  const shown = (tone: AgentBar['tone'] | null, rest: { pins: boolean; turn: boolean }) =>
    footShownOf({ bar: tone ? of(tone) : null, ...rest });
  assert.equal(shown('stop', { pins: true, turn: true }), 'stop');
  assert.equal(shown('busy', { pins: true, turn: true }), 'stop');
  assert.equal(shown('wait', { pins: true, turn: true }), 'pins');
  assert.equal(shown('wait', { pins: false, turn: true }), 'wait');
  assert.equal(shown(null, { pins: true, turn: true }), 'pins');
  assert.equal(shown(null, { pins: false, turn: true }), 'turn');
  assert.equal(shown(null, { pins: false, turn: false }), null);
});

test('a limit with no switch time takes the reset the agent status carries', () => {
  const a = view({
    status: {
      state: 'waiting',
      reason: 'wall',
      text: 'Usage limit',
      until: '2026-12-27T14:00:00Z',
      since: '2026-12-27T10:00:00Z',
      tasks: [],
    },
    account_switch: { cause: 'usage', from: 'review', phase: 'waiting', to: null, until: null, since: '2026-12-27T10:00:00Z' },
  });
  assert.equal(agentBarOf(a, ctx)?.reason, 'resets 14:00');
});
