// A story's done lines as task.get answers them: each line with the sub-tasks that cover it and its state, the numbers none covers, and each sub-task
// row's covers. A task with no lines gets none of these.
import type { LineAnswer, TaskDetail, TaskLine } from '@handline/contract';

export type LineRow = {
  id: number;
  state: string;
  parent?: number | null;
  lines?: { n: number; text: string }[];
  covers?: number[];
  answers?: LineAnswer[];
};
type Sub = TaskDetail['subtasks'][number];

export function lineFields(t: LineRow, kids: LineRow[], subs: Sub[]): Pick<TaskDetail, 'lines' | 'uncovered' | 'subtasks' | 'answers'> {
  const own = t.answers?.length ? { answers: t.answers } : {};
  if (!t.lines?.length) return { subtasks: subs, ...own };
  const live = kids.filter((k) => k.state !== 'discarded');
  const covers = (k: LineRow) => (k.state === 'discarded' ? [] : (k.covers ?? []).filter((n) => t.lines!.some((l) => l.n === n)));
  const lines: TaskLine[] = t.lines.map((l) => {
    const by = live.filter((k) => covers(k).includes(l.n));
    const answer = by.flatMap((k) => k.answers ?? []).find((a) => a.n === l.n);
    if (answer) return { ...l, covered_by: by.map((k) => k.id), state: 'answered', answer };
    const open = by.length > 0 && by.every((k) => k.state === 'done');
    return { ...l, covered_by: by.map((k) => k.id), state: open ? 'open' : 'not_started' };
  });
  return {
    ...own,
    lines,
    uncovered: lines.filter((l) => l.covered_by.length === 0).map((l) => l.n),
    subtasks: subs.map((s) => {
      const k = kids.find((r) => r.id === s.id);
      const ns = k ? covers(k) : [];
      return { ...s, covers: ns, covers_none: ns.length === 0 && s.state !== 'discarded' };
    }),
  };
}
