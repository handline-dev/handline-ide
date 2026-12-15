// What an agent's waited tasks (AgentView.waits_on.tasks) say in its line: what the viewer must do first, then who else acts.
import type { AgentView } from '@handline/client';
import { isPersonKey } from '@handline/app-core/shared';
import { STATE } from '#src/ui/taskLook.tsx';

export type Waited = NonNullable<NonNullable<AgentView['waits_on']>['tasks']>[number];

/** Whether `t` waits on the viewer: they act on it, or an ask to the owner is open on a task an agent acts on. */
export const onViewer = (t: Waited, me: string): boolean => t.acting === me || (t.state === 'waiting' && !isPersonKey(t.acting));

const BLOCKED = STATE.blocked.word;

/** Its state's word for the viewer, as look() has it: their own is Your turn, another person's turn is Waiting on. */
export const wordOf = (t: Waited, me: string): string => {
  if (t.state === 'draft') return STATE.draft.word;
  if (onViewer(t, me)) return STATE.waiting.word;
  return t.state === 'waiting' ? BLOCKED : STATE[t.state].word;
};

/** `items` under each `key`, in the order first met. */
export function groupBy<T, K>(items: readonly T[], key: (item: T) => K): Map<K, T[]> {
  const out = new Map<K, T[]>();
  for (const x of items) out.set(key(x), [...(out.get(key(x)) ?? []), x]);
  return out;
}

export type Part = { who: string | null; text: string; tasks: number[] };

/** `mine`: what the viewer must do; `others`: each other actor with the state of its tasks, tasks of one state together. */
export function waitParts(tasks: readonly Waited[], me: string): { mine: Part[]; others: Part[] } {
  const own = tasks.filter((t) => onViewer(t, me));
  const drafts = groupBy(
    own.filter((t) => t.state === 'draft'),
    (t) => t.for,
  );
  const mine: Part[] = [...drafts].map(([held, ds]) => ({
    who: null,
    text: `Run ${ds.length} ${ds.length === 1 ? 'draft' : 'drafts'} of`,
    tasks: [held],
  }));
  const turns = own.filter((t) => t.state !== 'draft').map((t) => t.task);
  if (turns.length) mine.push({ who: null, text: 'Your turn on', tasks: turns });
  const rest = groupBy(
    tasks.filter((t) => !onViewer(t, me)),
    (t) => `${t.acting} ${wordOf(t, me)}`,
  );
  // No word for Waiting on: before a number it would say the actor waits on that task.
  const others = [...rest.values()].map((ts) => ({
    who: ts[0].acting,
    text: wordOf(ts[0], me).replace(BLOCKED, ''),
    tasks: ts.map((t) => t.task),
  }));
  return { mine, others };
}
