// The moves this app started, for the Move window, the workspace's row and the status bar to read together: the window closes while
// the move goes on, and a move that failed leaves nothing on the daemon to read the stage it stopped at from.
import type { Workspace } from '@handline/client';
import { createStore } from '#src/persist/store.ts';

export type Moving = NonNullable<Workspace['moving']>;
export type Stage = Moving['stage'];
/** The daemon's order; a stage with nothing to do is left out of a move. */
export const STAGES: readonly Stage[] = ['wait', 'stop', 'clone', 'send', 'place'];

export type MoveRun = {
  name: string;
  fromName: string;
  /** The node id the workspace moves to, and the device row id its Settings page opens by. */
  to: string;
  toName: string;
  device: string;
  /** How many agents the workspace had when it began. */
  agents: number;
  phase: 'running' | 'done' | 'failed';
  /** Why a failed move stopped, in one line. */
  reason?: string;
  /** The last count each stage showed. */
  seen: Partial<Record<Stage, { done: number; total: number }>>;
  /** The stage it was in last. */
  at?: Stage;
};

const runs = createStore<Record<string, MoveRun>>({});
/** Workspaces whose Move window is open now. */
const windows = createStore<readonly string[]>([]);

export const useMoveRun = (ws: string): MoveRun | undefined => runs.useValue()[ws];
export const moveRunOf = (ws: string): MoveRun | undefined => runs.get()[ws];
export const moveWindowOpen = (ws: string): boolean => windows.get().includes(ws);

const put = (ws: string, change: (r: MoveRun) => MoveRun) => {
  const r = runs.get()[ws];
  if (r) runs.set({ ...runs.get(), [ws]: change(r) });
};

export const beginRun = (ws: string, run: Omit<MoveRun, 'phase' | 'seen'>) =>
  runs.set({ ...runs.get(), [ws]: { ...run, phase: 'running', seen: {} } });
export const endRun = (ws: string, phase: 'done' | 'failed', reason?: string) => put(ws, (r) => ({ ...r, phase, reason }));
export const clearRun = (ws: string) => {
  const kept = Object.entries(runs.get()).filter(([key]) => key !== ws);
  runs.set(Object.fromEntries(kept));
};
/** What the workspace's `moving` says now, kept for the stage list and for a failure's. */
export const noteMoving = (ws: string, m: Moving) =>
  put(ws, (r) => ({ ...r, at: m.stage, seen: { ...r.seen, [m.stage]: { done: m.done, total: m.total } } }));

export const windowOpened = (ws: string) => windows.set([...windows.get(), ws]);
export const windowClosed = (ws: string) => windows.set(windows.get().filter((w) => w !== ws));

/** The move's overall progress 0..100: the stages are four equal parts (wait and stop count as one), and the one under way adds its own
 * true count. A stage a move leaves out only moves it on at once, so the number never goes back. */
const PART: Record<Stage, number> = { wait: 0, stop: 0, clone: 1, send: 2, place: 3 };
export const percentOf = (m: Pick<Moving, 'done' | 'total' | 'stage'>): number => {
  const share = m.total > 0 ? Math.min(1, m.done / m.total) : 0;
  return Math.floor(((PART[m.stage] + share) / 4) * 100);
};

/** A refusal's last line: the reason after "so <workspace> stays on <machine>:". */
export const reasonOf = (message: string): string => {
  const at = message.search(/ stays on [^:]+: /);
  return at < 0 ? message : message.slice(message.indexOf(': ', at) + 2);
};
