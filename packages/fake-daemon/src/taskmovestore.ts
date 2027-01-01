// The device moves the fake keeps, of tasks and of agents: their actions, stages, and who may say Move now or Cancel of one.
import type { LastAction } from '@handline/contract';
import { FakeActions } from '#src/actions.ts';
import type { Canceller, FoundAction } from '#src/actioncancel.ts';
import { refused } from '#src/errors.ts';
import type { Walking } from '#src/taskmovewalk.ts';

export type MoveEdits = { carried: boolean; left: string[] };
type MoveKind = 'task_move' | 'agent_device_move';
const CANCELLED = 'The move was cancelled.';
const TOO_LATE = {
  now: 'The move is past waiting for the turn.',
  cancel: 'The move is past waiting for the turn: it can no longer be cancelled.',
};
/** Who says Move now or Cancel: the person, and whether they are an owner. */
export type Who = { key: string; owner: boolean };
type Outcome = { state: 'done' | 'failed' | 'cancelled'; said: string };

/** The moves of every task, by task number. */
export class FakeTaskMoves {
  /** How long each stage of a move is held. */
  stepMs = 500;
  /** A test or seed puts the stage a move stays at, as 'handoff'; null walks through. */
  holdAt: string | null = null;
  /** A test or seed puts the reason the next move fails with while copying, as "the agent is still working; …". */
  failNext: string | null = null;
  /** What a running task's move finds uncommitted on an online source: whether any edits come along, and the files left behind.
   * A test or seed puts null for edits that could not be taken. */
  edits: MoveEdits | null = { carried: true, left: [] };
  private actions = new FakeActions();
  private tasks = new Map<number, number>(); // action id -> task
  private holders = new Map<number, string>(); // task -> the agent its move is about, as the daemon records it for a queued send too
  private actionHolders = new Map<number, string>(); // action -> holder, so a failure follows only the holder it concerned
  private starters = new Map<string, string>(); // t<task> or agent -> the person who began its move; a seeded one has none
  private agents = new Map<number, { agent: string; person: string }>(); // by id of an agent_device_move action
  /** The device a person picked for each agent, the tasks a person chose a device for, and those set to Automatic. */
  picks = new Map<string, string>();
  chosen = new Set<number>();
  auto = new Set<number>();
  private walks = new Map<string, Walking & { changed: () => void }>(); // t<task> or agent -> its walk; a seeded move has none
  /** Tells of a task's change; the task store's owner sets it. */
  touch: (task: number) => void = () => {};

  beginAgent(agent: string, to: string, person: string): LastAction {
    const row = this.actions.begin('agent_device_move', agent, 'wait');
    row.target = to;
    row.cancellable = true;
    this.agents.set(row.id, { agent, person });
    this.starters.set(agent, person);
    return { ...row };
  }

  stageAgent(agent: string, stage: string): void {
    this.enter('agent_device_move', agent, stage);
  }

  walkAgent(agent: string, walking: Walking, changed: () => void): void {
    this.walks.set(agent, { ...walking, changed });
  }

  endAgent(agent: string, outcome: Outcome): void {
    this.finish('agent_device_move', agent, outcome);
  }

  /** Whether the agent's own device move runs. */
  ownMoving(agent: string): boolean {
    return !!this.actions.running('agent_device_move', agent);
  }

  /** The task whose running move is the agent's. */
  taskMoving(agent: string): number | undefined {
    const runs = ([task, holder]: [number, string]) => holder === agent && !!this.actions.running('task_move', `t${task}`);
    return [...this.holders].find(runs)?.[0];
  }

  /** The daemon runs one device move per agent: its own, or one task's. */
  refuseBusy(agent: string, task: number): void {
    this.refuseCrossed(this.ownMoving(agent) || (this.taskMoving(agent) ?? task) !== task);
  }

  /** Refused while the agent is moved by another action than the one asked for. */
  refuseCrossed(running: boolean): void {
    if (running) throw refused({ gate: 'state', reason: 'The agent is moving already.' });
  }

  /** agent.device.move_now of a move with no task. */
  moveNowAgent(agent: string, who: Who): void {
    this.mustWait({ kind: 'agent_device_move', key: agent }, TOO_LATE.now, who);
    this.walks.get(agent)!.moveNow();
  }

  /** agent.device.move_cancel of a move with no task. */
  cancelAgent(agent: string, who: Who): void {
    this.mustWait({ kind: 'agent_device_move', key: agent }, TOO_LATE.cancel, who);
    const walking = this.walks.get(agent)!;
    walking.stop();
    this.endAgent(agent, { state: 'cancelled', said: CANCELLED });
    walking.changed();
  }

  /** The newest move of the agent's device: its own, or that of the task it holds. */
  agentLast(agent: string, task?: number): LastAction | undefined {
    const own = this.actions.last(agent, 'agent_device_move');
    const held = task === undefined ? undefined : this.visible(task, agent);
    return held && (!own || held.id > own.id) ? held : own;
  }

  /** action.dismiss of an agent's move: 'none' for another kind's id. */
  dismissAgent(id: number): 'done' | 'running' | 'none' {
    return this.agents.has(id) ? this.actions.dismiss(id) : 'none';
  }

  last(task: number): LastAction | undefined {
    return this.actions.last(`t${task}`, 'task_move');
  }

  /** Begins the move's action; null when one runs for the task already. */
  begin(task: number, to: string, { cancellable = false, holder = '', by = '' } = {}): LastAction | null {
    if (this.actions.running('task_move', `t${task}`)) return null;
    this.walks.delete(`t${task}`);
    const row = this.actions.begin('task_move', `t${task}`, 'wait');
    row.target = to;
    row.cancellable = cancellable;
    this.tasks.set(row.id, task);
    this.holders.set(task, holder);
    this.actionHolders.set(row.id, holder);
    this.starters.set(`t${task}`, by);
    return { ...row };
  }

  visible(task: number, holder: string): LastAction | undefined {
    const action = this.last(task);
    return action && (action.state !== 'failed' || this.actionHolders.get(action.id) === holder) ? action : undefined;
  }

  /** Only a move at `wait` can still be cancelled or moved now. */
  stage(task: number, stage: string): void {
    this.enter('task_move', `t${task}`, stage);
  }

  walk(task: number, walking: Walking, changed: () => void): void {
    this.walks.set(`t${task}`, { ...walking, changed });
  }

  private enter(kind: MoveKind, key: string, stage: string): void {
    const row = this.actions.running(kind, key);
    if (row && stage !== 'wait') row.cancellable = false;
    this.actions.stage(kind, key, stage);
  }

  /** task.move_now: the move that waits stops the turn instead. A seeded one stays at `stopping`. */
  moveNow(task: number, who: Who): void {
    this.mustWait({ kind: 'task_move', key: `t${task}` }, TOO_LATE.now, who);
    const walking = this.walks.get(`t${task}`);
    if (walking) return walking.moveNow();
    this.stage(task, 'stopping');
    this.touch(task);
  }

  /** task.move_cancel: the move that waits is dropped, at the stage it was. */
  cancel(task: number, who: Who): void {
    this.mustWait({ kind: 'task_move', key: `t${task}` }, TOO_LATE.cancel, who);
    const walking = this.walks.get(`t${task}`);
    walking?.stop();
    this.end(task, { state: 'cancelled', said: CANCELLED });
    if (walking) walking.changed();
    else this.touch(task);
  }

  /** Refused when none runs, for anyone but the person who began it or an owner, and past the wait, in that order. */
  private mustWait({ kind, key }: { kind: MoveKind; key: string }, tooLate: string, who: Who): void {
    const row = this.actions.running(kind, key);
    const none = kind === 'task_move' ? 'The task has no move under way.' : 'The agent has no device move under way.';
    if (!row) throw refused({ gate: 'state', reason: none });
    const starter = this.starters.get(key);
    if (!who.owner && starter && starter !== who.key)
      throw refused({ gate: 'role', reason: 'Only the person who began the move, or an owner, can change it.' });
    if (!row.cancellable) throw refused({ gate: 'state', reason: tooLate });
  }

  end(task: number, outcome: Outcome): void {
    this.finish('task_move', `t${task}`, outcome);
  }

  private finish(kind: MoveKind, key: string, outcome: Outcome): void {
    const row = this.actions.running(kind, key);
    if (row) row.cancellable = false;
    this.actions.end(kind, key, outcome);
  }

  /** action.cancel finds a move too, cancelled as its move_cancel does. */
  findAction(id: number, by: Canceller): FoundAction | undefined {
    const task = this.tasks.get(id);
    const own = this.agents.get(id);
    // The row the id names, not its subject's newest: an old one is answered settled and never ends a later move.
    const action = task === undefined && !own ? undefined : this.actions.byId(id);
    if (!action) return undefined;
    const cancel = () => {
      if (by.role === 'agent') throw refused({ gate: 'role', reason: 'Only a person can cancel a move.' });
      const who = { key: by.caller, owner: by.role === 'owner' };
      if (task !== undefined) this.cancel(task, who);
      else this.cancelAgent(own!.agent, who);
      return by.ok('Cancelled.');
    };
    return { action, cancel };
  }

  /** action.dismiss of a move: the task it was on, 'running' while it runs, undefined for another kind's id. */
  dismiss(id: number): number | 'running' | undefined {
    const task = this.tasks.get(id);
    if (task === undefined) return undefined;
    return this.actions.dismiss(id) === 'running' ? 'running' : task;
  }
}
