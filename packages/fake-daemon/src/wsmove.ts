// What workspace.move says, or why it refuses, as the daemon's wsmove does: a machine set to Off or offline, this side or that, or
// a target on another Handline version, is refused and the workspace stays where it was, except a lent machine offline for over a
// minute, which it leaves from its remote.
import type { Workspace } from '@handline/contract';
import { Failure, invalidParams, refused } from '#src/errors.ts';
import type { MoveSide } from '#src/reach.ts';
import { SELF_NODE } from '#src/usage.ts';

/** The two sides of moving ws off machine on to machine: an unknown target is not_found, and the machine it is on already refused. */
export function moveSides(moveSide: (node: string) => MoveSide | undefined, ws: Workspace, [on, machine]: [string, string]) {
  const to = moveSide(machine);
  if (!to) throw new Failure('not_found', `no machine ${machine}`, { what: 'machine', name: machine });
  if (machine === on) throw refused({ gate: 'state', reason: `${ws.name} is on ${to.name} already.` });
  const from = moveSide(on) ?? { name: on, down: `${on} is offline`, offline: false, gone: false, runs: '' };
  return { from, to };
}

/** The move's answer from machine from to machine to; remote is whether a folder has a remote to clone it from. */
export function movedSaid({ ws, from, to, remote }: { ws: Workspace; from: MoveSide; to: MoveSide; remote: (folder: string) => boolean }) {
  if (from.gone) return offlineSaid({ ws, from, to, remote });
  if (from.offline)
    throw refused({
      gate: 'state',
      reason: `${from.name} went offline under a minute ago: move ${ws.name} again in a minute, or when it is back.`,
    });
  if (from.down) throw refused({ gate: 'state', reason: `${from.down}: move ${ws.name} when it is back.` });
  cannotTake(to, ws);
  return `${ws.name} moved to ${to.name}: its agents' next sessions start there from their handoffs, and its folder on ${from.name} is removed.`;
}

/** Refuses a target that is down, or on a Handline version the workspace's agents would wait for. */
function cannotTake(to: MoveSide, ws: Workspace) {
  if (to.down) throw refused({ gate: 'state', reason: `${to.down}: ${ws.name} can move there when it is back.` });
  if (to.runs) throw refused({ gate: 'state', reason: `${to.name} runs ${to.runs}.` });
}

/** A move off a machine offline for over a minute: each folder is cloned on the target from its remote (a seeded repo has one; a plain
 * or a made folder none, and stays behind, named), and a main folder with none is refused, as its only copy is on that machine. */
function offlineSaid({ ws, from, to, remote }: { ws: Workspace; from: MoveSide; to: MoveSide; remote: (folder: string) => boolean }) {
  cannotTake(to, ws);
  const folders = ws.folders.map((f) => f.path);
  if (!folders.length) throw refused({ gate: 'state', reason: `${ws.name} has no folder to move.` });
  if (!remote(folders[0])) throw refused({ gate: 'state', reason: `${ws.name} has no remote: its only copy is on ${from.name}.` });
  const left = folders.filter((f) => !remote(f));
  return (
    `${ws.name} moved to ${to.name} from its remote: its agents' next sessions start there from their handoffs and their branches' last ` +
    `pushed commits. Work not pushed from ${from.name} stays there.` +
    (left.length ? ` ${left.join(', ')} has no remote, so it stays on ${from.name}.` : '')
  );
}

/** What a move is of and to: the workspace (its segment, and the machines map that says where each is), both sides, and the repos that
 * have a remote to clone from. */
type Moved = { ws: Workspace; from: MoveSide; to: MoveSide; machines: Map<string, string>; seg: string; repos: { path: string }[] };

/** A workspace's last move as workspaces.list gives it. */
type LastAction = NonNullable<Workspace['last_action']>;

/** A move under way as workspaces.list gives it. */
export type Moving = NonNullable<Workspace['moving']>;

/** How long the fake holds each stage of a move open, so a screen can be built and shot against it. */
export const MOVE_STAGE_MS = 2500;

/** The stages of a move to machine `to`, in the daemon's order with counts that grow inside each, as a slow move shows them. */
export function moveSteps(to: string, since: number): Moving[] {
  const at = (stage: Moving['stage'], [done, total]: [number, number], waiting: string[] = []): Moving => ({
    stage,
    to,
    since,
    done,
    total,
    waiting,
  });
  const bytes = 48_000_000;
  return [
    at('wait', [1, 2], ['bob']),
    at('clone', [0, 1]),
    at('clone', [1, 1]),
    at('send', [0, bytes]),
    at('send', [bytes / 2, bytes]),
    at('send', [bytes, bytes]),
    at('place', [0, 2]),
    at('place', [1, 2]),
  ];
}

/** The moves held open, by workspace key: the daemon's move takes minutes, and a screen needs one to draw. */
export class HeldMoves {
  private held = new Map<string, Moving>();

  private timers = new Map<string, NodeJS.Timeout[]>();

  private undo = new Map<string, () => void>();

  private readonly changed: () => void;

  /** The last move of each workspace, as workspaces.list's last_action tells it until the next move begins. */
  private last = new Map<string, LastAction>();
  private nextId = 1;

  constructor(changed: () => void) {
    this.changed = changed;
  }

  /** w with its move under way, when one is held. */
  mark = (w: Workspace): Workspace => {
    const last = this.last.get(w.key);
    const marked = last ? { ...w, last_action: last } : w;
    return this.held.has(w.key) ? { ...marked, moving: this.held.get(w.key) } : marked;
  };

  /** Shows the move of workspace key to machine as under way for a while, one stage after another, then gone. */
  hold(key: string, machine: string, { undo, said }: { undo: () => void; said: string }): LastAction {
    const began = Math.floor(Date.now() / 1000);
    const action: LastAction = { id: this.nextId++, kind: 'move', state: 'running', stage: 'wait', said: '', started_at: began };
    this.last.set(key, action);
    const steps = moveSteps(machine, Math.floor(Date.now() / 1000));
    const timers: NodeJS.Timeout[] = [];
    const at = (ms: number, run: () => void) => timers.push(setTimeout(run, ms).unref());
    steps.forEach((step, i) =>
      at(i * MOVE_STAGE_MS, () => {
        this.held.set(key, step);
        this.changed();
      }),
    );
    at(steps.length * MOVE_STAGE_MS, () => {
      this.held.delete(key);
      this.timers.delete(key);
      this.undo.delete(key);
      this.last.set(key, { ...this.last.get(key)!, state: 'done', stage: 'done', said, ended_at: Math.floor(Date.now() / 1000) });
      this.changed();
    });
    this.timers.set(key, timers);
    this.undo.set(key, undo);
    this.held.set(key, steps[0]);
    this.changed();
    return action;
  }

  /** Begins the move of workspace key to machine: the workspace (its segment) is put on the machine at once, and back when the move is cancelled; a refusal movedSaid
   * throws is, unless wait, stored as the move's failed action and answered as it. It answers the action and what is said. */
  begin(key: string, ask: { machine: string; wait: boolean }, at: Moved) {
    let said: string;
    try {
      said = movedSaid({ ...at, remote: (f) => at.repos.some((r) => r.path === f) });
    } catch (e) {
      if (ask.wait || !(e instanceof Failure) || e.code !== 'refused') throw e;
      const action = this.refused(key, e.message);
      return { action, said: action.said };
    }
    const before = at.machines.get(at.seg);
    const set = (node?: string) => (!node || node === SELF_NODE ? at.machines.delete(at.seg) : at.machines.set(at.seg, node));
    set(ask.machine);
    return { action: this.hold(key, ask.machine, { undo: () => set(before), said }), said };
  }

  /** A refusal before the first stage, stored as the move's action that has failed. */
  private refused(key: string, said: string): LastAction {
    const now = Math.floor(Date.now() / 1000);
    const action: LastAction = { id: this.nextId++, kind: 'move', state: 'failed', stage: '', said, started_at: now, ended_at: now };
    this.last.set(key, action);
    this.changed();
    return action;
  }

  /** action.dismiss as the daemon answers it: a finished action no longer shows as its workspace's last one. */
  dismiss(id: unknown, ok: (said: string) => object) {
    if (typeof id !== 'number' || !Number.isInteger(id) || id < 1) throw invalidParams("action is an action's id", 'action');
    const found = [...this.last].find(([, a]) => a.id === id);
    if (!found) throw new Failure('not_found', `no action ${id}`, { what: 'action', name: String(id) });
    if (found[1].state === 'running')
      throw refused({ gate: 'state', reason: 'The action is still running: it can be hidden once it has ended.' });
    this.last.delete(found[0]);
    this.changed();
    return ok('Done.');
  }

  /** workspace.move.cancel as the daemon answers it: a move at any stage ends and the machine it was on is put back; none under way is
   * refused. ws names the workspace in the refusal. */
  cancel(key: string, ws: string) {
    const now = this.held.get(key);
    if (!now) throw refused({ gate: 'state', reason: `${ws} is not moving.` });
    this.timers.get(key)?.forEach(clearTimeout);
    this.timers.delete(key);
    this.held.delete(key);
    this.last.set(key, {
      ...this.last.get(key)!,
      state: 'cancelled',
      said: `The move of ${ws} was cancelled, so it stays where it was.`,
      ended_at: Math.floor(Date.now() / 1000),
    });
    this.undo.get(key)?.();
    this.undo.delete(key);
    this.changed();
    return { accepted: true };
  }
}
