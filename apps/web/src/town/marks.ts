// What an office says about its people beyond where they sit (Marks.tsx draws it): the mark over one on hold or stopped, the
// steps done of a task, and which tasks the papers on a desk are. Plain sums over what the town already holds, with no drawing in them.
import { effortWord, modelWord, ACTIVITY_WORD, type Activity } from '@handline/app-core/shared';
import type { Task } from '@handline/client';
import { type Person } from '#src/town/model.ts';
import { onViewer, type Waited } from '#src/ui/waitWords.ts';

/** The mark over a person: a pause sign on hold, a warning when stopped on a fault, at rest waiting on another's task an hourglass,
 *  and the Your turn hand (`you`) when it asks the viewer `me` something, or at rest one of the tasks it waits on is on them (not one
 *  they put off). */
export type Mark = 'held' | 'error' | 'waits' | 'you';
export function markOf(p: Pick<Person, 'activity' | 'waits'>, me: string): Mark | null {
  if (p.activity === 'held' || p.activity === 'error' || p.activity === 'you') return p.activity;
  if (p.activity !== 'resting' || !p.waits) return null;
  return p.waits.some((t) => onViewer(t, me)) ? 'you' : 'waits';
}

/** How far the Your turn hand reaches from its middle, in picture pixels: larger than the other marks, as it asks for the viewer. */
export const HAND_R = 7;
/** The middle of the Your turn hand about the top middle of a head `head`: beside it, clear of a name over the head, or right over it
 *  for one standing in line (`inLine`), whose neighbour stands where beside would be. */
export const handAt = (head: At, inLine = false): At =>
  inLine ? { x: head.x, y: head.y - HAND_R - 1.5 } : { x: head.x + 11, y: head.y + 2 };

/** The tasks a person's card names under Your turn while it asks the viewer `me`: those it waits on (AgentView.waits_on) that are on
 *  them, none put off. */
export const asksOf = (p: Pick<Person, 'activity'>, tasks: readonly Waited[] | null | undefined, me: string): Waited[] =>
  p.activity === 'you' ? (tasks ?? []).filter((t) => onViewer(t, me)) : [];

const STUCK: Activity[] = ['held', 'error'];

/** What hovering a person or its desk says: its name, its state when that needs a look, what it is doing and why it waits. */
export function tipOf(p: Person): string {
  const state = STUCK.includes(p.activity) || p.activity === 'you' ? ACTIVITY_WORD[p.activity] : null;
  const parts = [p.name, state, p.doing?.trim() || (state ? null : ACTIVITY_WORD[p.activity]), state ? p.why?.trim() : null];
  return parts.filter((t, i) => t && parts.indexOf(t) === i).join(' · ');
}

/** How many of a person's tasks wait behind the one it holds, in words; null when none does. */
export function waitingOf(p: Person): string | null {
  const n = Math.max(0, p.queue - (p.task ? 1 : 0));
  return n ? `${n} ${n === 1 ? 'task' : 'tasks'} waiting` : null;
}

/** A token count as people say it: 950, 120k, 1.2M. */
export const tokensOf = (n: number) =>
  n >= 999_500 ? `${Math.round(n / 100_000) / 10}M` : n >= 1000 ? `${Math.round(n / 1000)}k` : String(n);

/** A person's model and effort ("sonnet · high") and, when known, how full its context is, with its tokens when `used` is known
 *  ("Context 120k (25%)"); null with none of them. */
export function kindOf(p: Person, used?: number | null): string | null {
  const ctx = p.ctx == null ? null : used == null ? `Context ${Math.round(p.ctx)}%` : `Context ${tokensOf(used)} (${Math.round(p.ctx)}%)`;
  const parts = [p.model && modelWord(p.model), p.effort && effortWord(p.effort), ctx].filter(Boolean);
  return parts.length ? parts.join(' · ') : null;
}

/** How heavy the bag by a person's desk is, from how full its context is toward the point it starts a fresh session: none under
 *  10% (a fresh session, or no reading), then 1 to 3. */
export const loadOf = (ctx: number | null | undefined): number => (ctx == null || ctx < 10 ? 0 : ctx < 40 ? 1 : ctx < 70 ? 2 : 3);

export type At = { x: number; y: number };

/** `text` in at most `most` letters, the last an ellipsis when it was longer. */
export function cutTo(text: string, most: number): string {
  const letters = [...text.trim()];
  return letters.length <= most
    ? letters.join('')
    : `${letters
        .slice(0, most - 1)
        .join('')
        .trimEnd()}…`;
}

/** The steps done of a task as the bar shows them: the count, and the part done from 0 to 1. Null without a count. */
export function stepsOf(todo: { done: number; total: number } | null | undefined): { text: string; part: number } | null {
  if (!todo || !(todo.total >= 1)) return null;
  const done = Math.min(Math.max(0, todo.done), todo.total);
  return { text: `${done}/${todo.total}`, part: done / todo.total };
}

/** The tasks `key` owns that are not done, the papers on its desk, in the list's own order (the Tasks panel's). */
export const queueOf = <T extends Pick<Task, 'to' | 'state'>>(tasks: readonly T[], key: string): T[] =>
  tasks.filter((t) => t.to === key && (t.state === 'doing' || t.state === 'queued'));
