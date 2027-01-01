import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { AgentView } from '@handline/client';
import { agentBarOf, footShownOf, type AgentBar, type BarContext } from '#src/agent-bar.ts';
import type { TaskPlace } from '#src/task-place.ts';

const since = '2026-01-01T00:00:00Z';
const ctx: BarContext = {
  toolUpdateAllowed: true,
  account: (n) => n,
  tool: (v) => v,
  loginExpired: false,
  vendorOf: () => 'claude',
  device: 'Mac mini',
  workspace: 'shop',
  pausedTitle: 'Fix login',
  dismissedMove: null,
  clock: () => '14:00',
};
const view = (over: Partial<AgentView>): AgentView => ({ key: 'a1', name: 'lead', state: 'idle', ...over }) as AgentView;
const limit = (accounts: string[] = []) => ({ account: 'work', since, until: since, accounts, other_tools: [], first_reset: null });
const need = (kind: string, over = {}) => ({ kind, since, title: 't', text: 'Why.', source: 'daemon', ...over }) as AgentView['needs_you'];
const kind = (a: AgentView, over: Partial<BarContext> = {}) => agentBarOf(a, { ...ctx, ...over })?.kind ?? null;

test('an old tool shows its update state instead of the device unavailable wait', () => {
  const tool = { reason: 'cli_old', node: 'node', device: 'device', device_name: 'Air', vendor: 'codex' } as const;
  const action = {
    id: 1,
    kind: 'cli_update',
    state: 'running',
    stage: 'waiting',
    said: '',
    started_at: 1,
    progress: { done: 0, of: 2 },
  } as const;
  const make = (update: AgentView['tool_update']) => agentBarOf(view({ tool_update: update, seat_wait: 'machine_off' }), ctx);
  assert.deepEqual([make(tool)?.subject, make(tool)?.actions], ['codex is too old on Air', ['update_tool']]);
  assert.deepEqual(make({ ...tool, can_update: false })?.actions, []);
  assert.deepEqual(agentBarOf(view({ tool_update: tool }), { ...ctx, toolUpdateAllowed: false })?.actions, []);
  assert.deepEqual(
    [make({ ...tool, action })?.subject, make({ ...tool, action })?.reason],
    ['Updating codex on Air', 'waiting for 2 agents to finish'],
  );
  assert.equal(make({ ...tool, action: { ...action, progress: undefined } })?.reason, 'waiting for agents to finish');
  assert.equal(make({ ...tool, action: { ...action, stage: 'updating' } })?.reason, null);
  assert.equal(make({ ...tool, action: { ...action, state: 'failed' } })?.subject, 'codex not updated on Air');
});

test('nothing stops or holds a working agent', () => {
  assert.equal(kind(view({})), null);
});

test('a failed start is a stop with Restart and the daemon words', () => {
  const b = agentBarOf(view({ state: 'stalled', needs_you: need('start_failed', { text: "Couldn't start: exited with code 1." }) }), ctx);
  assert.deepEqual([b?.tone, b?.subject, b?.reason, b?.actions], ['stop', "Didn't start", 'exited with code 1', ['retry']]);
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
  const a = view({ limit_wait: limit(), seat_wait: 'machine_off', needs_login: { machine: 'n', vendor: 'claude', accounts: ['x'] } });
  assert.equal(kind(a), 'login');
  assert.equal(kind({ ...a, needs_login: null }), 'seat_machine');
});

test('the waits in their order: seat, pending move, limit, silent machine', () => {
  const pending = { to: 'personal', since, phase: 'scheduled' } as const;
  const held = { node: 'n', machine: 'Mac mini', silent_since: 5 };
  const a = view({ pending_move: pending, limit_wait: limit(), held_on: held });
  assert.equal(kind(a), 'pending_move');
  assert.deepEqual(agentBarOf(a, ctx)?.actions, ['move_now', 'cancel_move']);
  assert.equal(kind({ ...a, pending_move: null }), 'limit');
  const silent = agentBarOf({ ...a, pending_move: null, limit_wait: null }, ctx);
  assert.deepEqual([silent?.kind, silent?.subject, silent?.reason], ['machine_silent', 'Mac mini is offline', null]);
  assert.deepEqual(agentBarOf({ ...a, pending_move: null, limit_wait: limit(['p']) }, ctx)?.actions, ['switch']);
});

test('an expired login is a stop with Log in', () => {
  assert.equal(kind(view({ state: 'error' }), { loginExpired: true }), 'login_expired');
});

test('a move that did not run is an amber bar with Use account, until a limit wait or a pending move takes the place', () => {
  const failed = { to: 'gamma', reason: 'gamma is at its usage limit.', at: since };
  const b = agentBarOf(view({ move_failed: failed, limit_wait: limit(['p']) }), ctx);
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
      'Paused',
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

const login = { machine: 'studio', vendor: 'claude', accounts: ['alpha'] };
const placed = (state: TaskPlace['state'], { canMove = true, held = state } = {}): Partial<BarContext> => ({
  place: { node: 'air', device: "Ben's Air", shared: false, canMove, state, held, line: null, choices: { shared: [], own: [] } },
});

test('a login missing on a machine of the team is one bar for every agent that waits for it', () => {
  const bar = (others: number) => agentBarOf(view({ needs_login: login }), { ...ctx, loginOn: { device: 'Studio', others } });
  assert.deepEqual([bar(2)?.tone, bar(2)?.subject, bar(2)?.actions], ['wait', 'Not logged in on Studio', ['login']]);
  assert.deepEqual([bar(2)?.reason, bar(1)?.reason, bar(0)?.reason], ['2 more agents wait for it', '1 more agent waits for it', null]);
  assert.equal(kind(view({ needs_login: { ...login, accounts: [] } }), { loginOn: { device: 'Studio', others: 0 } }), 'connect');
  assert.equal(kind(view({ needs_login: login })), 'login');
});

test('the task of an agent says where it waits, moves or did not move', () => {
  const bar = (o: Partial<BarContext>) => agentBarOf(view({}), { ...ctx, ...o });
  const offline = bar(placed({ kind: 'offline', since: null }));
  assert.deepEqual([offline?.subject, offline?.reason, offline?.actions], ["Ben's Air is offline", null, ['take_over']]);
  assert.deepEqual(bar(placed({ kind: 'offline', since: null }, { canMove: false }))?.actions, []);
  const moving = bar(placed({ kind: 'moving', to: 'Mac mini', stage: 'copying', action: 5 }));
  assert.deepEqual([moving?.tone, moving?.subject, moving?.reason, moving?.step], ['busy', 'Moving to Mac mini', 'copying its work', 2]);
  const waits = bar(placed({ kind: 'moving', to: 'Mac mini', stage: 'wait', action: 5 }));
  assert.deepEqual(
    [waits?.tone, waits?.reason, waits?.actions],
    ['wait', 'when this turn ends', ['move_device_now', 'cancel_device_move']],
  );
  const state = { kind: 'failed', to: 'Mac mini', why: 'It restarted.', action: 7, endedAt: null } as const;
  const failed = bar(placed(state));
  assert.deepEqual(
    [failed?.subject, failed?.reason, failed?.actions],
    ['Did not move to Mac mini', 'It restarted', ['take_over', 'dismiss_task_move']],
  );
  assert.equal(bar({ ...placed(state, { held: null }), dismissedTaskMove: 7 }), null);
  const off = placed(state, { held: { kind: 'offline', since: null } });
  assert.deepEqual([bar(off)?.kind, bar({ ...off, dismissedTaskMove: 7 })?.kind], ['task_move_failed', 'device_offline']);
  const noLogin = { ...placed(state), loginOn: { device: "Ben's Air", others: 0 } };
  assert.equal(kind(view({ needs_login: login }), noLogin), 'task_move_failed');
  assert.equal(kind(view({ needs_login: login }), { ...noLogin, dismissedTaskMove: 7 }), 'login_on');
});

test("a failed move of an agent's device offers Try again to the person who can move it", () => {
  const actions = [true, false].map((canMove) => {
    const deviceMove = { kind: 'failed', to: 'Mac mini', why: 'It went offline.', action: 7, endedAt: null, canMove } as const;
    return agentBarOf(view({}), { ...ctx, deviceMove })?.actions;
  });
  assert.deepEqual(actions, [['try_move', 'dismiss_task_move'], ['dismiss_task_move']]);
});

test('a start held for the CPU limit is a wait bar with Start now', () => {
  const a = view({ status: { reason: 'load', text: 'Waiting: mini is at its CPU limit.' } as AgentView['status'] });
  const bar = agentBarOf(a, { ...ctx, device: 'mini' });
  assert.deepEqual(
    [bar?.tone, bar?.subject, bar?.reason, bar?.actions],
    ['wait', 'mini is busy', 'starts when it calms down', ['start_now']],
  );
  const held = agentBarOf({ ...a, task: { id: 7, title: 'Audit' } }, { ...ctx, device: 'mini', pausedTitle: 'Audit' });
  assert.deepEqual([held?.reason, held?.task], ['T7 Audit', 7]);
  const status = { ...a.status!, tasks: [8, 7] };
  const several = agentBarOf({ ...a, status }, { ...ctx, device: 'mini', pausedTitle: 'Sweep' });
  assert.deepEqual([several?.reason, several?.task, several?.tasks], ['T8 Sweep and 1 more', 8, [8, 7]]);
});

test('a task no device starts says why, with Start now for the task the daemon names', () => {
  const said = (reason: string) => {
    const bar = agentBarOf(view({ status: { reason, text: '', tasks: [9, 12] } as unknown as AgentView['status'] }), ctx);
    return [bar?.tone, bar?.subject, bar?.reason, bar?.actions, bar?.task, bar?.tasks];
  };
  assert.deepEqual(said('devices_busy'), ['wait', 'Every device is busy', null, ['start_on'], 9, []]);
  assert.deepEqual(said('devices_picked'), ['wait', 'Waiting to start', 'no device starts your tasks by itself', ['start_on'], 9, []]);
  assert.deepEqual(said('devices_closed'), ['wait', 'Waiting to start', 'no device is open to you', [], 9, []]);
});

test('a start held for memory pressure is a busy device too', () => {
  const a = view({ status: { reason: 'load', text: 'Waiting: mini is under memory pressure.' } as AgentView['status'] });
  assert.equal(agentBarOf(a, { ...ctx, device: 'mini' })?.subject, 'mini is busy');
});

test("the agent's own waiting task, sent to a device, says where it starts or that it did not", () => {
  const at = (state: object) => agentBarOf(view({}), { ...ctx, place: { device: 'mini', state, held: null } as never });
  assert.equal(at({ kind: 'starting' })?.subject, 'Starting on mini');
  const failed = at({ kind: 'unstarted', to: 'mini', why: 'No account.' });
  assert.deepEqual([failed?.subject, failed?.reason, failed?.actions], ['Did not start on mini', 'No account', ['start_on']]);
});

const later = '2026-01-02T00:00:00Z';
const stalled = view({ state: 'stalled', needs_you: need('stuck') });
const moveFailed = (at: string | null) => {
  const ms = at ? Date.parse(at) : null;
  return { kind: 'failed', to: 'mini', why: 'No room.', action: 7, endedAt: ms === null ? null : ms / 1000, canMove: true } as const;
};

test("the person's device move takes a stop's place, and Dismiss gives it back", () => {
  const at = (o: Partial<BarContext>) => agentBarOf(stalled, { ...ctx, ...o });
  const moving = at({ deviceMove: { kind: 'moving', to: 'mini', stage: 'stopping' } });
  assert.deepEqual([moving?.kind, moving?.tone, moving?.over?.kind], ['task_moving', 'busy', 'stuck']);
  const failed = at({ deviceMove: moveFailed(later) });
  assert.deepEqual([failed?.subject, failed?.tone, failed?.actions], ['Did not move to mini', 'stop', ['try_move', 'dismiss_task_move']]);
  const state = moveFailed(null);
  assert.equal(at(placed(state))?.kind, 'task_move_failed');
  assert.equal(at({ deviceMove: moveFailed(later), dismissedTaskMove: 7 })?.kind, 'stuck');
});

test('an account move takes a stop place too: a waiting one keeps its tone, a failed one turns red', () => {
  const pending = { to: 'personal', since, phase: 'scheduled' } as const;
  const waiting = agentBarOf({ ...stalled, pending_move: pending }, ctx)!;
  assert.deepEqual([waiting.kind, waiting.tone, waiting.actions], ['pending_move', 'wait', ['move_now', 'cancel_move']]);
  assert.equal(footShownOf({ bar: waiting, pins: true, turn: true }), 'stop');
  const failed = agentBarOf({ ...stalled, move_failed: { to: 'gamma', reason: 'r', at: later } }, ctx);
  assert.deepEqual([failed?.kind, failed?.tone], ['move_failed', 'stop']);
});

test('a move that failed before the stop began stays behind it', () => {
  const now = view({ state: 'stalled', needs_you: need('stuck', { since: later }) });
  assert.equal(kind(now, { deviceMove: moveFailed(since) }), 'stuck');
  assert.equal(kind({ ...now, move_failed: { to: 'gamma', reason: 'r', at: since } }), 'stuck');
});

test('an account move picked after a device move failed takes its place', () => {
  const deviceMove = moveFailed(since);
  const pending = { to: 'personal', since: later, phase: 'scheduled' } as const;
  assert.equal(kind({ ...stalled, pending_move: pending }, { deviceMove }), 'pending_move');
  const failed = { to: 'gamma', reason: 'r', at: later };
  assert.equal(kind({ ...stalled, move_failed: failed }, { deviceMove }), 'move_failed');
  assert.equal(kind({ ...stalled, move_failed: { ...failed, at: since } }, { deviceMove: moveFailed(later) }), 'task_move_failed');
});

test("a helper that waits at its account's limit has the bar of any agent there", () => {
  const by = { kind: 'limit', says: 'work is at its limit' } as const;
  const at = (over: Partial<AgentView>) => agentBarOf(view(over), { ...ctx, helperStart: { kind: 'waiting', why: '', by } });
  assert.deepEqual(at({ limit_wait: limit(['p']) }), agentBarOf(view({ limit_wait: limit(['p']) }), ctx));
  assert.deepEqual(at({ limit_wait: limit(['p']) })?.actions, ['switch']);
  assert.deepEqual(at({})?.actions, ['start_on']);
});

test('a helper that waits says the cause and what gets past it, else the words of the daemon', () => {
  const said = (kind?: 'busy' | 'offline' | 'limit') => {
    const by = kind ? { kind, says: 'mini is so' } : null;
    const bar = agentBarOf(view({}), { ...ctx, helperStart: { kind: 'waiting', why: 'accounts over pace', by } });
    return [bar?.kind, bar?.subject, bar?.reason, bar?.actions];
  };
  assert.deepEqual(said('busy'), ['load', 'mini is so', null, ['start_on']]);
  assert.deepEqual(said('offline'), ['device_offline', 'mini is so', null, ['start_on']]);
  assert.deepEqual(said('limit'), ['limit', 'mini is so', null, ['start_on']]);
  assert.deepEqual(said(), ['start_wait', 'Waiting to start', 'accounts over pace', ['start_on']]);
});

test("a stopped helper gets the seat's stop bar, a helper with no need gets none", () => {
  const helper = { hired_from: 'a0' } as Partial<AgentView>;
  assert.deepEqual(agentBarOf(view({ ...helper, state: 'stalled', needs_you: need('stuck') }), ctx)?.actions, ['retry']);
  assert.equal(kind(view(helper)), null);
});
