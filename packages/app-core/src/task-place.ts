// Where a task runs, the same on the Mac and the phone: the machine, what holds the work there, its words, and the Run on choices.
import type { AgentView, Methods, Node, TaskDetail } from '@handline/client';
import { clockOrDay } from '#src/time.ts';

type Places = Methods['task.places']['result'];
type LoginNeed = NonNullable<AgentView['needs_login']>;

/** What holds the work or is being done about it: a move first, then the machine, then the login. */
type PlaceState =
  | { kind: 'moving'; to: string; stage: string }
  | { kind: 'failed'; to: string; why: string; action: number }
  | { kind: 'offline'; since: string | null }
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
type PlaceLine = { text: string; tone: 'muted' | 'wait'; action: 'take_over' | 'login' | null };

type RunOnChoice = { to: string; title: string; sub: string | null; current: boolean };

const STAGE: Record<string, string> = { draining: 'waiting for its turn to end', reading: 'checking its branch' };
export const moveStage = (stage: string): string | null => STAGE[stage] ?? null;

/** A machine that left the team is on no list any more, and the task still names it. */
const GONE = 'Removed device';
const nameOf = (nodes: readonly Node[], id: string | undefined) => nodes.find((n) => n.id === id)?.name ?? GONE;

/** A login the person can make there: an account of theirs is logged out, and the tool is installed. */
export const canLogIn = (need: LoginNeed | null | undefined): need is LoginNeed => !!need && need.accounts.length > 0 && !need.tool_missing;

/** Where an open task runs; null before it has a machine, and once it has ended. */
export function taskPlaceOf(o: {
  task: Pick<TaskDetail, 'state' | 'device' | 'last_action'>;
  nodes: readonly Node[];
  places: Places | undefined;
  /** The login its agent misses (AgentView.needs_login). */
  need: LoginNeed | null | undefined;
  me: string;
  /** The name of the tool its agent runs. */
  tool: string;
}): TaskPlace | null {
  const { task, nodes, places, need } = o;
  const node = task.device;
  if (!node || task.state === 'done' || task.state === 'discarded') return null;
  const held = offlineOf(nodes, node) ?? (canLogIn(need) && need.machine === node ? ({ kind: 'login', need } as const) : null);
  const place = {
    node,
    device: nameOf(nodes, node),
    shared: places?.places.find((p) => p.node === node)?.shared ?? false,
    canMove: places?.can_move ?? false,
    state: moveOf(task.last_action, nodes) ?? held,
    held,
  };
  return { ...place, line: lineOf(place, o.tool), choices: choicesOf(node, o) };
}

function moveOf(action: TaskDetail['last_action'], nodes: readonly Node[]): PlaceState | null {
  if (action?.kind !== 'task_move') return null;
  const to = nameOf(nodes, action.target);
  if (action.state === 'running') return { kind: 'moving', to, stage: action.stage };
  if (action.state === 'failed') return { kind: 'failed', to, why: action.said.trim(), action: action.id };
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
    case 'moving':
      return { text: [`Moving to ${s.to}`, moveStage(s.stage)].filter(Boolean).join(' · '), tone: 'muted', action: null };
    case 'failed':
      return { text: s.why ? `Did not move to ${s.to}: ${s.why}` : `Did not move to ${s.to}`, tone: 'wait', action: move };
    case 'offline':
      return { text: s.since ? `Offline since ${clockOrDay(s.since)}, waiting` : 'Offline, waiting', tone: 'wait', action: move };
    case 'login':
      // eslint-disable-next-line handline/copy -- the agreed words
      return { text: `Your ${tool} account isn't logged in here, waiting`, tone: 'wait', action: 'login' };
  }
}

/** One that is offline cannot take the task and is left out. */
function choicesOf(at: string, o: Parameters<typeof taskPlaceOf>[0]): TaskPlace['choices'] {
  const { places, nodes, me, tool } = o;
  if (!places) return { shared: [], own: [] };
  const rows = places.places.flatMap((p) => {
    const node = nodes.find((n) => n.id === p.node);
    return node?.online ? [{ ...p, name: node.name, mine: node.person === me }] : [];
  });
  // The mark is on the choice that would leave the task where it is.
  const onLeast = places.shared === at;
  const missing = `Your ${tool} account isn't logged in here`; // copy-ok: the agreed words
  const shared = rows
    .filter((r) => r.shared)
    .map((r) => ({
      to: r.node,
      title: r.name,
      sub: r.logged_in ? 'Shared' : `Shared · ${missing}`,
      current: r.node === at && !onLeast,
    }));
  const least = places.shared && nodes.find((n) => n.id === places.shared)?.name;
  const any = least ? [{ to: 'shared', title: 'Any shared device', sub: `The least busy one now: ${least}`, current: onLeast }] : [];
  const own = rows
    .filter((r) => !r.shared && r.mine)
    .map((r) => ({ to: r.node, title: r.name, sub: r.logged_in ? null : missing, current: r.node === at }));
  return { shared: [...any, ...shared], own };
}
