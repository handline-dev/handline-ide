// A parent task waits on each open sub-task, so task.get lists them as blockers too.
import type { TaskDetail } from '@handline/client';

/** The blockers that are not the task's own sub-tasks: what it really waits on. */
export const outsideBlockers = (t: Pick<TaskDetail, 'blockers' | 'children'>) => t.blockers.filter((b) => !t.children.includes(b.task));

/** The agent whose files a task names: its owner, or when that is no agent the last one that handed it on. */
export const filesAgent = (t: { to: string; handoffs: { from: string }[] }, agents: { key: string }[]): string | null =>
  [t.to, ...t.handoffs.map((h) => h.from).reverse()].find((k) => agents.some((a) => a.key === k)) ?? null;
