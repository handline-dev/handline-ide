// The one bar over the message box for what stops or holds an agent, the same on the Mac and the phone: which one shows, and its words.
import type { AgentView } from '@handline/client';
import { activityOf } from '#src/activity.ts';
import { setGoingOf } from '#src/set-going.ts';
import { canLogIn, moveStage, type TaskPlace } from '#src/task-place.ts';
import { clockOrDay } from '#src/time.ts';

export type BarTone = 'stop' | 'wait' | 'busy';
export type BarAction =
  | 'retry'
  | 'login'
  | 'accounts'
  | 'connect'
  | 'install'
  | 'switch'
  | 'move_now'
  | 'cancel_move'
  | 'dismiss_move'
  | 'take_over'
  | 'dismiss_task_move'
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
  /** The task a pause holds first (Run this one runs it), else null. */
  task: number | null;
};

/** What shows in the one slot over the message box: one thing at a time, in this order. */
export type FootShown = 'stop' | 'pins' | 'wait' | 'turn' | null;

/** Which one thing the slot shows: a stop or a try under way, the requests that wait on the person, a wait, then the turn's own row. */
export function footShownOf(input: { bar: AgentBar | null; pins: boolean; turn: boolean }): FootShown {
  if (input.bar && input.bar.tone !== 'wait') return 'stop';
  if (input.pins) return 'pins';
  if (input.bar) return 'wait';
  return input.turn ? 'turn' : null;
}

/** What the screen knows that the agent view does not carry: names, the account that wants a login, the account a switch would take. */
export type BarContext = {
  name: string;
  /** A person's name for an account, and for a tool. */
  account: (name: string) => string;
  tool: (vendor: string) => string;
  /** The agent's own account needs a login. */
  loginExpired: boolean;
  /** The room left on the account a switch would take, null when no other account is there. */
  spare: { account: string; room: number | null } | null;
  /** Names the view does not carry: the workspace's device and the workspace. */
  device: string | null;
  workspace: string | null;
  /** The title of the first task a pause holds. */
  pausedTitle: string | null;
  /** The failed move the person closed (its time), so its bar stays away. */
  dismissedMove: string | null;
  /** Where its current task runs, in a team of more than one machine or person; left out where that says nothing. */
  place?: TaskPlace | null;
  /** The machine its login is missing on, and how many other agents wait for that login; left out as `place` is. */
  loginOn?: { device: string; others: number } | null;
  /** The failed task move the person closed (its action's id), so its bar stays away. */
  dismissedTaskMove?: number | null;
  clock: (iso: string) => string;
  ago: (seconds: number) => string;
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
  ...over,
});

/** When a limit resets: the switch's own time, else the one the agent's status carries, the same time its task rows read. */
const resetOf = (a: AgentView, until: string | null | undefined) =>
  until ?? (a.status?.reason === 'wall' ? (a.status.until ?? null) : null);

/** The one bar to show, stops before waits; null when nothing stops or holds the agent. */
export function agentBarOf(a: AgentView, c: BarContext): AgentBar | null {
  const act = activityOf(a);
  if (a.status?.reason === 'retry')
    return bar('busy', 'starting_again', 'Starting again', { reason: plain(a.status.text).replace(/^Starting again\s*·\s*/i, '') || null });
  return loginOnOf(a, c) ?? stopOf(a, c, act) ?? placeOf(c) ?? waitOf(a, c);
}

/** One login on a machine lets every agent that waits for it start there. A move, which takes the task away from there, goes first. */
function loginOnOf(a: AgentView, c: BarContext): AgentBar | null {
  if (!c.loginOn || !canLogIn(a.needs_login)) return null;
  const move = taskMoveOf(c);
  if (move) return move;
  const { device, others } = c.loginOn;
  const more = others === 1 ? '1 more agent' : `${others} more agents`;
  const waiting = others > 0 ? `${c.name} and ${more} wait for it` : `${c.name} waits for it`; // copy-ok: the agreed words
  return bar('wait', 'login_on', `Not logged in on ${device}`, {
    reason: waiting,
    actions: ['login'],
  });
}

const takeOver = (c: BarContext): BarAction[] => (c.place?.canMove ? ['take_over'] : []);

/** The move of the task the agent works on, under way or failed and not dismissed. */
function taskMoveOf(c: BarContext): AgentBar | null {
  const at = c.place?.state;
  if (at?.kind === 'moving') return bar('busy', 'task_moving', `Moving to ${at.to}`, { reason: moveStage(at.stage) });
  if (at?.kind === 'failed' && at.action !== c.dismissedTaskMove)
    return bar('wait', 'task_move_failed', `Did not move to ${at.to}`, {
      reason: plain(at.why) || null,
      actions: [...takeOver(c), 'dismiss_task_move'],
    });
  return null;
}

/** Its move, else that its machine is offline. */
function placeOf(c: BarContext): AgentBar | null {
  const move = taskMoveOf(c);
  if (move) return move;
  const at = c.place?.held;
  if (at?.kind !== 'offline') return null;
  return bar('wait', 'device_offline', `${c.place?.device} is offline`, {
    reason: at.since ? `the task waits there since ${clockOrDay(at.since)}` : 'the task waits there',
    actions: takeOver(c),
  });
}

function stopOf(a: AgentView, c: BarContext, act: string | null): AgentBar | null {
  const login = a.needs_login;
  if (login) {
    const tool = c.tool(login.vendor);
    if (login.tool_missing) return bar('stop', 'install', `${c.name} needs ${tool}`, { actions: ['install'] });
    if (!login.accounts.length)
      return bar('stop', 'connect', `${c.name} runs on ${tool}`, { reason: 'not connected', actions: ['connect'] });
    return bar('stop', 'login', `${c.name} needs your ${tool} account`, { actions: ['login'] });
  }
  const need = a.needs_you?.source === 'daemon' && a.needs_you.kind !== 'switch_offer' ? a.needs_you : null;
  const base = need ? { since: need.since, detail: need.detail ?? null } : {};
  const said = need?.text ? plain(need.text).replace(/^could(?: not|n't) start:\s*/i, '') : null;
  if (need && act) {
    if (need.kind === 'start_failed' || need.kind === 'no_session')
      return bar('stop', 'start_failed', `${c.name} didn't start`, { ...base, reason: said, actions: ['retry'] });
    if (need.kind === 'stuck')
      return bar('stop', 'stuck', `${c.name} stopped answering`, { ...base, reason: said ?? "Restarts didn't help", actions: ['retry'] });
    if (need.kind === 'credits' || a.status?.reason === 'wall' || a.status?.reason === 'full')
      return bar('stop', 'no_account', `No account can run ${c.name}`, { ...base, reason: said, actions: ['accounts'] });
    // The words are the agreed copy: the subject names the agent and what it is stuck at.
    if (need.kind === 'trust' || need.kind === 'dialog')
      // eslint-disable-next-line handline/copy
      return bar('stop', 'dialog', `${c.name} is stuck at a start-up dialog`, { ...base, reason: said });
  }
  if (c.loginExpired && !need)
    return bar('stop', 'login_expired', 'Login expired', { reason: a.account ? c.account(a.account) : null, actions: ['login'] });
  // A stall the daemon raised no need for: what gets it going is the same try again.
  if (setGoingOf(a, act ?? '', { login: false, spare: false }) === 'retry')
    return bar('stop', 'stuck', `${c.name} stopped answering`, { actions: ['retry'] });
  return null;
}

function waitOf(a: AgentView, c: BarContext): AgentBar | null {
  const paused = a.status?.reason === 'paused' ? a.status.tasks : [];
  if (paused.length > 0) {
    const more = paused.length - 1;
    return bar('wait', 'paused', `${c.name} paused`, {
      reason: `T${paused[0]} ${c.pausedTitle ?? ''}${more > 0 ? ` and ${more} more` : ''}`.trim(),
      task: paused[0],
      actions: ['run_one', 'resume_all'],
    });
  }
  if (a.seat_wait === 'machine_off')
    return bar('wait', 'seat_machine', `${c.device ?? 'Device'} unavailable`, { reason: `${c.name} starts when it is back` });
  if (a.seat_wait === 'not_allowed')
    return bar('wait', 'seat_allowed', `None of your accounts allowed ${c.workspace ? `in ${c.workspace}` : 'here'}`);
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
      actions: c.spare ? ['switch', 'dismiss_move'] : ['dismiss_move'],
    });
  const s = a.account_switch;
  if (s?.phase === 'waiting')
    return bar('wait', 'limit', `${c.account(s.from)} at its limit`, {
      reason: resetOf(a, s.until) ? `resets ${c.clock(resetOf(a, s.until)!)}` : null,
      actions: c.spare ? ['switch'] : [],
    });
  if (a.held_on && a.held_on.silent_since !== null)
    return bar('wait', 'machine_silent', `${a.held_on.machine} is offline`, { reason: `silent ${c.ago(a.held_on.silent_since)}` });
  return null;
}
