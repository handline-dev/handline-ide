// The one bar over the message box for what stops or holds an agent, the same on the Mac and the phone: which one shows, and its words.
import type { AgentView } from '@handline/client';
import { activityOf } from '#src/activity.ts';
import { limitLine } from '#src/limit-wait.ts';
import { setGoingOf } from '#src/set-going.ts';
import { canLogIn, MOVE_STEPS, moveStage, type TaskPlace } from '#src/task-place.ts';
import type { HeldBy, StandbyWait } from '#src/wait-cause.ts';

export type BarTone = 'stop' | 'wait' | 'busy';
export type BarAction =
  | 'retry'
  | 'update_tool'
  | 'login'
  | 'accounts'
  | 'connect'
  | 'install'
  | 'switch'
  | 'switch_tool'
  | 'move_now'
  | 'switch_now'
  | 'cancel_switch'
  | 'try_switch'
  | 'dismiss_switch'
  | 'cancel_move'
  | 'move_device_now'
  | 'cancel_device_move'
  | 'dismiss_move'
  | 'take_over'
  | 'dismiss_task_move'
  | 'start_now'
  | 'start_on'
  | 'change_mode'
  | 'try_move'
  | 'run_one'
  | 'resume_all';
export type AgentBar = {
  tone: BarTone;
  /** What it is, for the screen to pick its mark and its tests to name. */
  kind: string;
  subject: string;
  reason: string | null;
  actions: BarAction[];
  /** When it began: the stop's place among the chat's lines. */
  since: string | null;
  /** The daemon's raw words behind the stop, for the record in the stream. */
  detail: string | null;
  /** The task a pause holds first (Run this one runs it), or the first that waits for a busy device; else null. */
  task: number | null;
  /** That task's title, once read. */
  title: string | null;
  /** Every task the pause or the busy device holds, the one that starts first on top. */
  tasks: number[];
  /** Of a device move or a switch of model under way, the step it is at, from 0; else null. */
  step: number | null;
  /** How many steps that has in all. */
  steps: number;
  /** The stop a move's bar stands over: the agent is still stopped. */
  over?: AgentBar;
};

/** What shows in the one slot over the message box: one thing at a time, in this order. */
export type FootShown = 'stop' | 'pins' | 'wait' | 'turn' | null;

/** Which one thing the slot shows: a stop or a try under way, the requests that wait on the person, a wait, then the turn's own row. */
export function footShownOf(input: { bar: AgentBar | null; pins: boolean; turn: boolean }): FootShown {
  if (input.bar && (input.bar.tone !== 'wait' || input.bar.over)) return 'stop';
  if (input.pins) return 'pins';
  if (input.bar) return 'wait';
  return input.turn ? 'turn' : null;
}

/** A helper's task before it works: waiting (the reader may start it on a device), sent to one, or not started there. Words are
 * ready to show; `by` is what holds it, where a person can get past that. */
type HelperStart =
  { kind: 'waiting'; why: string; by: HeldBy | null } | { kind: 'sent'; device: string } | { kind: 'failed'; device: string; why: string };

/** What the screen knows that the agent view does not carry: names, the account that wants a login. */
export type BarContext = {
  /** Whether this reader may update the device holding the old tool. */
  toolUpdateAllowed?: boolean;
  /** A person's name for an account, and for a tool. */
  account: (name: string) => string;
  tool: (vendor: string) => string;
  /** The switch of model, effort or tool as it is said, from app-data's switchSaid; without it no bar says one. */
  switchSaid?: { to: string; says: string | null; step: number | null; steps: number } | null;
  /** The agent's own account needs a login. */
  loginExpired: boolean;
  /** The tool an account runs, undefined until the accounts are read. */
  vendorOf: (name: string) => string | undefined;
  /** Names the view does not carry: the workspace's device and the workspace. */
  device: string | null;
  workspace: string | null;
  /** The title of the task the bar names (its `task`), null until the screen has read it. */
  pausedTitle: string | null;
  /** The failed move the person closed (its time), so its bar stays away. */
  dismissedMove: string | null;
  /** Where its current task runs, in a team of more than one machine or person; left out where that says nothing. */
  place?: TaskPlace | null;
  /** The machine its login is missing on, and how many other agents wait for that login; left out as `place` is. */
  loginOn?: { device: string; others: number } | null;
  /** Its work waits because a Mac is on Standby (standbyOf); left out by a screen that does not say it. */
  standby?: StandbyWait | null;
  /** Where the start of a helper's own task stands, while it has not started. */
  helperStart?: HelperStart | null;
  /** The move of the agent's device under way or failed (agent.places.last_action), with a task or without. */
  deviceMove?:
    | { kind: 'moving'; to: string; stage: string }
    | { kind: 'failed'; to: string; why: string; action: number; endedAt: number | null; canMove: boolean }
    | null;
  /** The failed task move the person closed (its action's id), so its bar stays away. */
  dismissedTaskMove?: number | null;
  clock: (iso: string) => string;
};

/** The daemon's reason in a line: one sentence, no closing full stop. */
const plain = (text: string) => text.trim().replace(/\.$/, '');
// eslint-disable-next-line @typescript-eslint/max-params -- the four parts of every bar, read at each call
const bar = (tone: BarTone, kind: string, subject: string, over: Partial<AgentBar> = {}): AgentBar => ({
  tone,
  kind,
  subject,
  reason: null,
  actions: [],
  since: null,
  detail: null,
  task: null,
  title: null,
  tasks: [],
  step: null,
  steps: MOVE_STEPS.length,
  ...over,
});

/** The one bar to show, stops before waits; null when nothing stops or holds the agent. */
export function agentBarOf(a: AgentView, c: BarContext): AgentBar | null {
  const update = a.tool_update;
  if (update) {
    const tool = c.tool(update.vendor);
    const action = update.action;
    const running = action?.state === 'running';
    const waiting = running && action.stage === 'waiting';
    const count = action?.progress?.of;
    if (running)
      return bar('busy', 'tool_updating', `Updating ${tool} on ${update.device_name}`, {
        reason: waiting ? `waiting for ${count === undefined ? '' : `${count} `}${count === 1 ? 'agent' : 'agents'} to finish` : null,
      });
    const failed = action?.state === 'failed';
    return bar('wait', 'tool_old', `${tool} ${failed ? 'not updated' : 'is too old'} on ${update.device_name}`, {
      actions: update.can_update === false || !c.toolUpdateAllowed ? [] : ['update_tool'],
    });
  }
  // A helper that has not started: whatever else is wrong, starting it on another device is what gets it going.
  if (c.helperStart) return helperLimitOf(a, c) ?? helperStartOf(c.helperStart);
  const act = activityOf(a);
  if (a.status?.reason === 'retry')
    return bar('busy', 'starting_again', 'Starting again', { reason: plain(a.status.text).replace(/^Starting again\s*·\s*/i, '') || null });
  const stop = stopOf(a, c, act);
  return loginOnOf(a, c) ?? (stop ? (moveOverOf(a, c, stop) ?? stop) : (placeOf(c) ?? waitOf(a, c)));
}

/** The person's own move, under way or failed, in the stop's place: a failed one only while it is the later of the two. */
function moveOverOf(a: AgentView, c: BarContext, stop: AgentBar): AgentBar | null {
  const began = stop.since ?? a.status?.since;
  const older = (ms: number | null) => ms !== null && !!began && ms < Date.parse(began);
  const at = c.deviceMove ?? c.place?.state;
  const device = at?.kind === 'moving' || (at?.kind === 'failed' && !older(at.endedAt && at.endedAt * 1000)) ? taskMoveOf(c) : null;
  const account = accountMoveOf(a, c);
  const accountAt = account?.since ? Date.parse(account.since) : null;
  const stays = account?.kind === 'move_failed' && older(accountAt);
  // An account move picked after the device move failed is the later of the two.
  const failedAt = device?.kind === 'task_move_failed' && at?.kind === 'failed' ? (at.endedAt ?? 0) * 1000 : null;
  const newer = failedAt !== null && !!account && !stays && (accountAt === null || accountAt > failedAt);
  const move = newer ? account : (device ?? (stays ? null : account));
  if (!move) return null;
  const failed = move.kind === 'task_move_failed' || move.kind === 'move_failed';
  return { ...move, tone: failed ? 'stop' : move.tone, over: stop };
}

/** A start that failed on `device`, in the words of the chat and of the task's page. */
export const startFailed = (at: { device: string; why: string }) => ({ says: `Did not start on ${at.device}`, reason: at.why || null });

function helperStartOf(at: HelperStart): AgentBar {
  if (at.kind === 'sent') return bar('busy', 'starting_on', `Starting on ${at.device}`);
  if (at.kind === 'failed') {
    const { says, reason } = startFailed(at);
    return bar('wait', 'start_failed_on', says, { reason, actions: ['start_on'] });
  }
  if (!at.by) return bar('wait', 'start_wait', 'Waiting to start', { reason: at.why, actions: ['start_on'] });
  return bar('wait', HELD_KIND[at.by.kind], at.by.says, { actions: ['start_on'] });
}

/** A helper that waits at its account's limit has the bar any agent has there: the account is what gets past it, not a start. */
const helperLimitOf = (a: AgentView, c: BarContext): AgentBar | null =>
  c.helperStart?.kind === 'waiting' && c.helperStart.by?.kind === 'limit' && a.limit_wait ? limitOf(a.limit_wait, c) : null;

function limitOf(wait: NonNullable<AgentView['limit_wait']>, c: BarContext): AgentBar {
  const { subject, reason, action } = limitLine(wait, c);
  return bar('wait', 'limit', subject, { reason, actions: action ? [action] : [] });
}

/** The bar an agent has for the same cause. */
const HELD_KIND = { busy: 'load', offline: 'device_offline', limit: 'limit' } as const;

/** One login on a machine lets every agent that waits for it start there. A move, which takes the task away from there, goes first. */
function loginOnOf(a: AgentView, c: BarContext): AgentBar | null {
  if (!c.loginOn || !canLogIn(a.needs_login)) return null;
  const move = taskMoveOf(c);
  if (move) return move;
  const { device, others } = c.loginOn;
  const more = others === 1 ? '1 more agent' : `${others} more agents`;
  const waiting = others > 0 ? `${more} ${others === 1 ? 'waits' : 'wait'} for it` : null; // copy-ok: the agreed words
  return bar('wait', 'login_on', `Not logged in on ${device}`, {
    reason: waiting,
    actions: ['login'],
  });
}

const takeOver = (c: BarContext): BarAction[] => (c.place?.canMove ? ['take_over'] : []);
const tryMove = (c: BarContext): BarAction[] => (c.deviceMove?.kind === 'failed' && c.deviceMove.canMove ? ['try_move'] : []);

/** The move of the task the agent works on, under way or failed and not dismissed. */
function taskMoveOf(c: BarContext): AgentBar | null {
  const at = c.deviceMove ?? c.place?.state;
  if (at?.kind === 'moving' && at.stage === 'wait')
    return bar('wait', 'task_move_waiting', `Moving to ${at.to}`, {
      reason: moveStage(at.stage),
      actions: ['move_device_now', 'cancel_device_move'],
    });
  if (at?.kind === 'moving') {
    const step = MOVE_STEPS.findIndex((x) => x === at.stage);
    return bar('busy', 'task_moving', `Moving to ${at.to}`, { reason: moveStage(at.stage), step: step < 0 ? null : step });
  }
  // The agent's own task that waits, sent to a device.
  if (at?.kind === 'starting') return helperStartOf({ kind: 'sent', device: c.place!.device });
  if (at?.kind === 'unstarted') return helperStartOf({ kind: 'failed', device: at.to, why: plain(at.why) });
  if (at?.kind === 'failed' && at.action !== c.dismissedTaskMove)
    return bar('wait', 'task_move_failed', `Did not move to ${at.to}`, {
      reason: plain(at.why) || null,
      // Offline, its work is taken over: that says what is lost.
      actions: [...(c.deviceMove && c.place?.held?.kind !== 'offline' ? tryMove(c) : takeOver(c)), 'dismiss_task_move'],
    });
  return null;
}

/** Its move, else that its machine is offline. */
function placeOf(c: BarContext): AgentBar | null {
  const move = taskMoveOf(c);
  if (move) return move;
  const at = c.place?.held;
  if (at?.kind !== 'offline') return null;
  return bar('wait', 'device_offline', `${c.place?.device} is offline`, { actions: takeOver(c) });
}

function stopOf(a: AgentView, c: BarContext, act: string | null): AgentBar | null {
  const login = a.needs_login;
  if (login) {
    const tool = c.tool(login.vendor);
    if (login.tool_missing) return bar('stop', 'install', `Needs ${tool}`, { actions: ['install'] });
    if (!login.accounts.length) return bar('stop', 'connect', `Runs on ${tool}`, { reason: 'not connected', actions: ['connect'] });
    return bar('stop', 'login', `Needs your ${tool} account`, { actions: ['login'] });
  }
  const need = a.needs_you?.source === 'daemon' ? a.needs_you : null;
  const base = need ? { since: need.since, detail: need.detail ?? null } : {};
  const said = need?.text ? plain(need.text).replace(/^could(?: not|n't) start:\s*/i, '') : null;
  if (need && act) {
    if (need.kind === 'start_failed' || need.kind === 'no_session')
      return bar('stop', 'start_failed', "Didn't start", { ...base, reason: said, actions: ['retry'] });
    if (need.kind === 'stuck')
      return bar('stop', 'stuck', 'Stopped answering', { ...base, reason: said ?? "Restarts didn't help", actions: ['retry'] });
    if (need.kind === 'credits')
      return bar('stop', 'no_account', 'No account can run this agent', { ...base, reason: said, actions: ['accounts'] });
    if (need.kind === 'trust' || need.kind === 'dialog')
      return bar('stop', 'dialog', 'Stuck at a start-up dialog', { ...base, reason: said });
  }
  if (c.loginExpired && !need)
    return bar('stop', 'login_expired', 'Login expired', { reason: a.account ? c.account(a.account) : null, actions: ['login'] });
  // A stall the daemon raised no need for: what gets it going is the same try again.
  if (setGoingOf(a, act ?? '', { login: false }) === 'retry') return bar('stop', 'stuck', 'Stopped answering', { actions: ['retry'] });
  return null;
}

/** The tasks a pause or a busy device holds; under a busy device with none named, the current one. */
function heldTasksOf(a: AgentView): number[] {
  const reason = a.status?.reason;
  if (reason !== 'paused' && reason !== 'load') return [];
  const named = a.status?.tasks ?? [];
  return named.length || reason === 'paused' || !a.task ? named : [a.task.id];
}

/** The parts of a bar that names held tasks: `reason` is them in one string, for a screen that draws no more. */
function held(ids: number[], title: string | null): Pick<AgentBar, 'reason' | 'task' | 'title' | 'tasks'> {
  const [first, ...rest] = ids;
  const more = rest.length ? ` and ${rest.length} more` : '';
  return { reason: `T${first} ${title ?? ''}${more}`.trim(), task: first ?? null, title, tasks: ids };
}

/** Why no device starts a task by itself, by the daemon's reason. */
const NO_DEVICE: Partial<Record<NonNullable<AgentView['status']>['reason'], string>> = {
  devices_standby: 'no other device to work',
  devices_closed: 'no device is open to you',
};

/** Start now where another device could be given the work by hand; the mode only on the Mac that is on Standby. */
function standbyBar(wait: StandbyWait, task: number | null): AgentBar {
  const actions: BarAction[] = [...(wait.start ? ['start_on' as const] : []), ...(wait.change ? ['change_mode' as const] : [])];
  return bar('wait', 'standby', wait.subject, { reason: wait.reason, actions, task });
}

function waitOf(a: AgentView, c: BarContext): AgentBar | null {
  if (c.standby) return standbyBar(c.standby, a.status?.standby?.task ?? null);
  if (a.status?.reason === 'devices_busy')
    return bar('wait', 'load', 'Every device is busy', { actions: ['start_on'], task: a.status.tasks?.[0] ?? null });
  const noDevice = a.status && NO_DEVICE[a.status.reason];
  // A device is picked for the first task named. With none open to the reader there is nothing to pick.
  if (noDevice) {
    const actions: BarAction[] = a.status?.reason === 'devices_closed' ? [] : ['start_on'];
    return bar('wait', 'no_device', 'Waiting to start', { reason: noDevice, actions, task: a.status?.tasks?.[0] ?? null });
  }
  const ids = heldTasksOf(a);
  if (a.status?.reason === 'paused' && ids.length > 0)
    return bar('wait', 'paused', 'Paused', { ...held(ids, c.pausedTitle), actions: ['run_one', 'resume_all'] });
  if (a.status?.reason === 'load') {
    return bar('wait', 'load', `${c.device ?? 'Device'} is busy`, {
      ...(ids.length ? held(ids, c.pausedTitle) : { reason: 'starts when it calms down' }),
      actions: ['start_now'],
    });
  }
  if (a.seat_wait === 'machine_off')
    return bar('wait', 'seat_machine', `${c.device ?? 'Device'} unavailable`, { reason: 'starts when it is back' });
  if (a.seat_wait === 'not_allowed')
    return bar('wait', 'seat_allowed', `None of your accounts allowed ${c.workspace ? `in ${c.workspace}` : 'here'}`);
  // A move of its account waiting or under way comes first: both buttons would act on it, not on the switch.
  const move = a.pending_move ? accountMoveOf(a, c) : (switchOf(a, c) ?? accountMoveOf(a, c));
  if (move) return move;
  if (a.limit_wait) return limitOf(a.limit_wait, c);
  if (a.held_on && a.held_on.silent_since !== null) return bar('wait', 'machine_silent', `${a.held_on.machine} is offline`);
  return null;
}

/** The switch of model, effort or tool: waiting for the turn's end, under way, or failed. */
function switchOf(a: AgentView, c: BarContext): AgentBar | null {
  const now = a.setting_switch;
  const said = c.switchSaid;
  if (!now || !said) return null;
  const subject = now.step === 'failed' ? `Did not switch to ${said.to}` : `Switching to ${said.to}`;
  if (now.step === 'failed')
    return bar('wait', 'switch_failed', subject, { reason: now.why ? plain(now.why) : null, actions: ['try_switch', 'dismiss_switch'] });
  if (said.says !== null) return bar('busy', 'switching', subject, { reason: said.says, step: said.step, steps: said.steps });
  return bar('wait', 'pending_switch', subject, { reason: 'when this turn ends', actions: ['switch_now', 'cancel_switch'] });
}

/** The move to another account, waiting, under way or failed and not dismissed. */
function accountMoveOf(a: AgentView, c: BarContext): AgentBar | null {
  const move = a.pending_move;
  if (move?.phase === 'stopping')
    return bar('busy', 'moving', `Switching to account ${c.account(move.to)}`, { reason: 'writing the handoff note' });
  if (move)
    return bar('wait', 'pending_move', `Moving to ${c.account(move.to)}`, {
      reason: 'when this turn ends',
      actions: ['move_now', 'cancel_move'],
    });
  // A kept move that could not run: the daemon clears it when a move lands or a new session starts.
  const failed = a.move_failed;
  if (failed && failed.at !== c.dismissedMove)
    return bar('wait', 'move_failed', `Did not move to ${c.account(failed.to)}`, {
      reason: plain(failed.reason),
      since: failed.at,
      actions: a.limit_wait?.accounts.length ? ['switch', 'dismiss_move'] : ['dismiss_move'],
    });
  return null;
}
