// What the Run window of a plan's drafts counts: which drafts start now, which wait, and which are left out of this run.
import type { Task, TaskDetail } from '@handline/client';
import { isPersonKey } from '#src/chat.ts';

/** The open tasks that hold a draft up: its blockers still open. */
export const startsAfter = (t: Pick<Task, 'blocked_by'>, open: Set<number>) => (t.blocked_by ?? []).filter((n) => open.has(n));

/** The draft's opener has asked to change it: that agent's turn is on top of the draft, which stays a draft until it is queued. */
export const isChanging = (t: Pick<Task, 'state' | 'from' | 'turns'>): boolean =>
  t.state === 'draft' && !!t.from && t.turns?.at(-1)?.agent === t.from;

/** Whose turn an ask to change puts on the draft: its opener's. None when a person opened it, or the opener is also its owner, who is
 *  told by the comment alone. */
export const changeTurn = (t: Pick<Task, 'from' | 'to'>): string | undefined =>
  t.from && t.from !== t.to && !isPersonKey(t.from) ? t.from : undefined;

export interface RunPlan {
  /** What Run queues: neither skipped nor being changed. */
  runs: Task[];
  now: number;
  wait: number;
  /** Skipped or being changed. */
  left: number;
  /** The blockers of `d` that are left out of this run, so it starts once those run. */
  leftBehind: (d: Task) => number[];
}

export function runPlanOf({ drafts, open, skipped }: { drafts: Task[]; open: Set<number>; skipped: Set<number> }): RunPlan {
  const out = new Set(drafts.filter((d) => skipped.has(d.id) || isChanging(d)).map((d) => d.id));
  const runs = drafts.filter((d) => !out.has(d.id));
  const now = runs.filter((d) => !startsAfter(d, open).length).length;
  return { runs, now, wait: runs.length - now, left: out.size, leftBehind: (d) => startsAfter(d, open).filter((n) => out.has(n)) };
}

export type Group = { key: string; head: string | null; warn?: boolean; drafts: Task[] };

/** The drafts under the first story line each covers, in the lines' order; those covering none last; one plain list with no lines. */
export function groupsOf(drafts: Task[], story: Pick<TaskDetail, 'lines' | 'subtasks'> | undefined): Group[] {
  if (!story?.lines?.length) return [{ key: 'all', head: null, drafts }];
  const coversOf = (id: number) => story.subtasks.find((x) => x.id === id)?.covers ?? [];
  const groups: Group[] = story.lines.map((l) => ({
    key: `line-${l.n}`,
    head: l.text,
    drafts: drafts.filter((d) => coversOf(d.id)[0] === l.n),
  }));
  const placed = new Set(groups.flatMap((g) => g.drafts.map((d) => d.id)));
  groups.push({ key: 'none', head: 'Serves no goal of the story', warn: true, drafts: drafts.filter((d) => !placed.has(d.id)) });
  return groups.filter((g) => g.drafts.length);
}

/** A plan's sub-tasks as its Run reads them: the drafts, and the tasks that still hold them (`open`, every one not done). */
export function planDrafts(kids: readonly Task[]): { live: Task[]; drafts: Task[]; open: Set<number> } {
  const live = kids.filter((x) => x.state !== 'discarded');
  return { live, drafts: live.filter((x) => x.state === 'draft'), open: new Set(live.filter((x) => x.state !== 'done').map((x) => x.id)) };
}

/** Whether Run starts these drafts with no window to show their order: one draft, not being changed, that waits on nothing. */
export const runsAtOnce = (drafts: readonly Task[], open: Set<number>): boolean =>
  drafts.length === 1 && !isChanging(drafts[0]) && !startsAfter(drafts[0], open).length;
