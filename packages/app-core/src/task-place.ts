// Where a task runs, the same on the Mac and the phone: the machine, what holds the work there, its words, and the Run on choices.
import type { AgentView, Methods, Node, TaskDetail } from '@handline/client';
import { type Directory, plainRefs } from '#src/names.ts';
import { clockOrDay } from '#src/time.ts';
import { waitCause } from '#src/wait-cause.ts';

type Places = Methods['task.places']['result'];
type LoginNeed = NonNullable<AgentView['needs_login']>;

/** What holds the work or is being done about it: a move first, then the machine, then the login. */
type PlaceState =
  | { kind: 'moving'; to: string; stage: string; action: number }
  | { kind: 'failed'; to: string; why: string; action: number; endedAt: number | null }
  | { kind: 'offline'; since: string | null }
  /** A waiting task sent to a device, until it works there. */
  | { kind: 'starting' }
  /** That send failed. */
  | { kind: 'unstarted'; to: string; why: string }
  | { kind: 'login'; need: LoginNeed };

export type TaskPlace = {
  node: string;
  device: string;
  /** It is a machine shared with the reader. */
  shared: boolean;
  /** The reader may move the task now. */
  canMove: boolean;
  state: PlaceState | null;
  /** What holds the work there whatever became of a move: what is left to say once a failed move is dismissed. */
  held: PlaceState | null;
  /** The line under the device; null while nothing holds the work. */
  line: PlaceLine | null;
  /** The Run on menu: any shared machine and each shared one, then the reader's own. */
  choices: { shared: RunOnChoice[]; own: RunOnChoice[] };
};

/** What the row says under the device: its tone, and the button beside it. */
type PlaceLine = { text: string; tone: 'muted' | 'wait'; action: 'take_over' | 'login' | 'start' | null };

export type RunOnChoice = {
  to: string;
  title: string;
  /** A device that takes other people's work; not set on "Automatic". */
  shared: boolean;
  /** On "Automatic" (and Start now's "Any shared device"): the name of the one it means now. */
  leastBusy: string | null;
  /** The account the work's tool needs is not logged in there. */
  loginMissing: boolean;
  current: boolean;
  /** Why it cannot be picked; null when it can. */
  unavailable: string | null;
  /** That is because it is offline. */
  offline: boolean;
};

/** The stages of a device move after its wait, in the order the daemon reports them; it skips the ones a move does not need. */
export const MOVE_STEPS = ['stopping', 'handoff', 'copying', 'starting'] as const;

const STAGE: Record<string, string> = {
  wait: 'when this turn ends',
  stopping: 'stopping its turn',
  handoff: 'writing its handoff',
  copying: 'copying its work',
  starting: 'starting there',
};
export const moveStage = (stage: string): string | null => STAGE[stage] ?? null;

const STEP_WORD = { stopping: 'Stop its turn', handoff: 'Write its handoff', copying: 'Copy its work', starting: 'Start on' } as const;

export type MoveStep = { step: (typeof MOVE_STEPS)[number]; words: string; state: 'over' | 'now' | 'next'; note: string | null };

/** The steps of a move under way, from its `stage` on, with `to` the device it goes to. `seen` are the stages this screen saw: a step before
 * the stage that it never saw was passed over by the daemon and is left out. Empty while the move waits for the turn. */
export function moveStepsOf(o: { stage: string; to: string; seen: readonly string[] }): MoveStep[] {
  const at = MOVE_STEPS.findIndex((x) => x === o.stage);
  if (at < 0) return [];
  return MOVE_STEPS.flatMap((step, i) => {
    if (i < at && !o.seen.includes(step)) return [];
    const words = step === 'starting' ? `${STEP_WORD[step]} ${o.to}` : STEP_WORD[step];
    const note = step === 'copying' ? 'Commits and uncommitted edits' : null;
    return [{ step, words, state: i < at ? 'over' : i === at ? 'now' : 'next', note } as const];
  });
}

/** What the confirm of an immediate move asks: `device` is the one it names, `edits` what the task's menu says of uncommitted edits. */
export function moveConfirmOf(o: { agent: string; device: string; turn: boolean; edits: string | null }) {
  // eslint-disable-next-line handline/copy -- the agreed words
  const goes = o.turn ? 'stops its turn, writes a handoff and goes on there.' : 'goes on there.';
  return {
    title: `Move to ${o.device} now?`,
    message: [`${o.agent} ${goes}`, o.edits].filter(Boolean).join(' '),
    confirmText: 'Move now',
  };
}

/** A machine that left the team is on no list any more, and the task still names it. */
const GONE = 'Removed device';
const nameOf = (nodes: readonly Node[], id: string | undefined) => nodes.find((n) => n.id === id)?.name ?? GONE;

/** A login the person can make there: an account of theirs is logged out, and the tool is installed. */
export const canLogIn = (need: LoginNeed | null | undefined): need is LoginNeed => !!need && need.accounts.length > 0 && !need.tool_missing;

/** Where an open task runs; null before it has a machine, and once it has ended. */
export function taskPlaceOf(o: {
  task: Pick<TaskDetail, 'state' | 'device' | 'last_action' | 'waiting'>;
  nodes: readonly Node[];
  places: Places | undefined;
  /** The login its agent misses (AgentView.needs_login). */
  need: LoginNeed | null | undefined;
  me: string;
  /** The name of the tool its agent runs. */
  tool: string;
}): TaskPlace | null {
  const { task, nodes, places, need } = o;
  // A waiting task changes device only when its send ends well: until then the device it was sent to is the one to show.
  const send = sendOfTask(task);
  // One that failed left the task where it was.
  const node = send?.state === 'failed' ? (task.device ?? send.target) : (send?.target ?? task.device);
  if (!node || task.state === 'done' || task.state === 'discarded') return null;
  const held = offlineOf(nodes, node) ?? (canLogIn(need) && need.machine === node ? ({ kind: 'login', need } as const) : null);
  const place = {
    node,
    device: nameOf(nodes, node),
    shared: places?.places.find((p) => p.node === node)?.shared ?? false,
    canMove: places?.can_move ?? false,
    state: (send ? sendOf(send, nodes) : moveOf(task.last_action, nodes)) ?? held,
    held,
  };
  return {
    ...place,
    line: lineOf(place, o.tool),
    choices: choicesOf({ at: node, asks: places ? [places] : [], nodes, me: o.me }),
  };
}

function moveOf(action: TaskDetail['last_action'], nodes: readonly Node[]): PlaceState | null {
  if (action?.kind !== 'task_move') return null;
  const to = nameOf(nodes, action.target);
  if (action.state === 'running') return { kind: 'moving', to, stage: action.stage, action: action.id };
  if (action.state === 'failed')
    return { kind: 'failed', to, why: action.said.trim(), action: action.id, endedAt: action.ended_at ?? null };
  return null;
}

/** The send of a waiting task that its page still tells: under way or failed, or done while nothing has said it waits again (the
 * helper is coming up). A done move stays on the task, so one it has since waited after says nothing. */
export function sendOfTask(task: Pick<TaskDetail, 'state' | 'device' | 'last_action' | 'waiting'>) {
  const action = task.last_action;
  if (task.state !== 'queued' || action?.kind !== 'task_move') return null;
  return action.state !== 'done' || (!task.waiting && task.device === action.target) ? action : null;
}

function sendOf(action: NonNullable<TaskDetail['last_action']>, nodes: readonly Node[]): PlaceState | null {
  if (action.state === 'running' || action.state === 'done') return { kind: 'starting' };
  if (action.state === 'failed') return { kind: 'unstarted', to: nameOf(nodes, action.target), why: action.said.trim() };
  return null;
}

function offlineOf(nodes: readonly Node[], id: string): PlaceState | null {
  const node = nodes.find((n) => n.id === id);
  return node?.online ? null : { kind: 'offline', since: node?.last_seen ?? null };
}

function lineOf(place: Pick<TaskPlace, 'state' | 'canMove'>, tool: string): PlaceLine | null {
  const s = place.state;
  if (!s) return null;
  const move = place.canMove ? 'take_over' : null;
  switch (s.kind) {
    case 'starting':
      return { text: 'Starting a helper', tone: 'muted', action: null };
    case 'unstarted':
      return { text: s.why ? `Did not start on ${s.to}: ${s.why}` : `Did not start on ${s.to}`, tone: 'wait', action: 'start' };
    case 'moving':
      // At its last step the task's device is already the new one: the steps say the rest.
      if (s.stage === 'starting') return null;
      // Past the wait its steps say where it is.
      return {
        text: [`Moving to ${s.to}`, s.stage === 'wait' ? moveStage(s.stage) : null].filter(Boolean).join(' · '),
        tone: 'muted',
        action: null,
      };
    case 'failed':
      return { text: s.why ? `Did not move to ${s.to}: ${s.why}` : `Did not move to ${s.to}`, tone: 'wait', action: move };
    case 'offline':
      return { text: s.since ? `Offline since ${clockOrDay(s.since)}, waiting` : 'Offline, waiting', tone: 'wait', action: move };
    case 'login':
      // eslint-disable-next-line handline/copy -- the agreed words
      return { text: `Your ${tool} account isn't logged in here, waiting`, tone: 'wait', action: 'login' };
  }
}

/** The devices of a menu that can be picked. */
export const pickable = (choices: readonly RunOnChoice[]): RunOnChoice[] => choices.filter((c) => !c.unavailable);

/** Why none of `places`, one device's row for each task, can move there. */
function refusalOf(node: Node, places: Places['places']): string | null {
  if (!node.online) return 'Offline';
  return places.map((p) => p.unavailable_reason).find(Boolean) ?? null;
}

/** The devices the tasks (or the agent) on `at` can go to, and those they cannot, with why; Automatic leads them. Tasks `leaving` an
 * offline device are offered no way back to it, though it is online again while the pick is open. */
export function choicesOf(o: {
  at: string;
  asks: readonly Pick<Places, 'places' | 'chosen' | 'automatic'>[];
  nodes: readonly Node[];
  me: string;
  leaving?: boolean;
}): TaskPlace['choices'] {
  const { at, asks, me, leaving } = o;
  const nodes = leaving ? o.nodes.filter((n) => n.id !== at) : o.nodes;
  const [first] = asks;
  if (!first) return { shared: [], own: [] };
  const rows = first.places.flatMap((p) => {
    const node = nodes.find((n) => n.id === p.node);
    const all = asks.flatMap((a) => a.places.filter((x) => x.node === p.node));
    if (!node || all.length < asks.length) return [];
    // Of the device the work is on, only that it is offline is said: no row's reason counts there.
    const unavailable = refusalOf(node, p.node === at ? [] : all);
    const loginMissing = all.some((x) => !x.logged_in) && p.node !== at;
    return [{ ...p, name: node.name, mine: node.person === me, unavailable, offline: unavailable === 'Offline', loginMissing }];
  });
  // The check is on Automatic or on the device a person picked, never both.
  const picked = asks.every((a) => a.chosen);
  const choice = (r: (typeof rows)[number]): RunOnChoice => ({
    to: r.node,
    title: r.name,
    shared: r.shared,
    leastBusy: null,
    loginMissing: r.loginMissing,
    current: picked && r.node === at,
    unavailable: r.unavailable,
    offline: r.offline,
  });
  const same = asks.every((a) => a.automatic === first.automatic);
  const automatic: RunOnChoice = {
    to: 'automatic',
    title: 'Automatic',
    shared: false,
    leastBusy: (same && nodes.find((n) => n.id === first.automatic)?.name) || null,
    loginMissing: false,
    current: asks.every((a) => !a.chosen),
    unavailable: null,
    offline: false,
  };
  const shared = rows.filter((r) => r.shared).map(choice);
  const own = rows.filter((r) => !r.shared && r.mine).map(choice);
  // Automatic takes tasks away only where it means one device for all.
  return { shared: leaving && !automatic.leastBusy ? shared : [automatic, ...shared], own };
}

/** Start now is offered for a task that waits to start and that the reader may send. */
const startOffered = (places: Places | undefined): places is Places & { wait_reason: string } => !!places?.wait_reason && places.can_move;

/** The Start on menu: any shared device and each shared one, then the reader's own, those that cannot start it included, with why the task
 * waits. Null where Start now is not offered. */
export function startChoicesOf(o: { places: Places | undefined; nodes: readonly Node[]; me: string }) {
  if (!startOffered(o.places)) return null;
  const { wait_reason: reason, shared: pick } = o.places;
  const rows = o.places.places.flatMap((p) => {
    const node = o.nodes.find((n) => n.id === p.node);
    if (!node || (!p.shared && node.person !== o.me)) return [];
    const choice: RunOnChoice = {
      to: p.node,
      title: node.name,
      shared: p.shared,
      leastBusy: null,
      loginMissing: p.unavailable_reason === 'Not logged in',
      current: false,
      unavailable: p.unavailable_reason,
      offline: p.unavailable_reason === 'Offline',
    };
    return [choice];
  });
  const least = pick ? o.nodes.find((n) => n.id === pick)?.name : undefined;
  const any: RunOnChoice[] = least
    ? [
        {
          to: 'shared',
          title: 'Any shared device',
          shared: false,
          leastBusy: least,
          loginMissing: false,
          current: false,
          unavailable: null,
          offline: false,
        },
      ]
    : [];
  return { reason, shared: [...any, ...rows.filter((r) => r.shared)], own: rows.filter((r) => !r.shared) };
}

/** The note under the Start on menu. `ran` is the device the task ran on before, whose uncommitted edits stay there. */
export function startFoot(o: { agent: string; own: boolean; ran: string | null }): string {
  // eslint-disable-next-line handline/copy -- the agreed words
  const own = 'Starts there now, even at its CPU limit.';
  // eslint-disable-next-line handline/copy -- the agreed words
  const helper = `A helper starts it there now. ${o.agent} keeps its own task.`;
  const what = o.own ? own : helper;
  // eslint-disable-next-line handline/copy -- the agreed words
  return o.ran ? `${what} Edits not committed stay on ${o.ran}.` : what;
}

/** The daemon's words on a start, as a bar shows them: the cause alone, its names written out. */
export const startWords = (dir: Directory, text: string): string => plainRefs(dir, waitCause(text.trim()));

/** The first task of `agent`'s queue that waits because no helper has room, or was sent to a device and is not there yet, while the agent is on
 * another one. */
export function noRoomOf<T extends { id: number; waiting?: { on: string } | null; last_action?: { kind: string; state: string } | null }>(
  queued: readonly T[],
  current: number | undefined,
) {
  const sent = (t: T) => t.last_action?.kind === 'task_move' && t.last_action.state !== 'done';
  return current === undefined ? undefined : queued.find((t) => t.id !== current && (t.waiting?.on === 'full' || sent(t)));
}
