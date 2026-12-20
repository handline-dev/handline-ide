import { Check, CircleDot, Clock, Hand, Hourglass, Layers, LoaderCircle, X, type LucideProps } from 'lucide-react';
import { isPersonKey } from '@handline/app-core/shared';
import { useMe } from '@handline/app-react';
import { taskOutcome } from '@handline/app-core/tasks';
import type { ReactNode } from 'react';
import type { Task } from '@handline/client';

/** Doing: a circle turning slowly, the sidebar's working agent; still when motion is reduced. */
const Turning = (p: LucideProps) => <LoaderCircle {...p} className={`spin-slow ${p.className ?? ''}`} />;

const QUIET = 'bg-surface text-muted';

/** Each state's look: its word, and its fill with the text colour on it. Green is working, yellow the person's turn, red failed; the rest are gray. */
export const STATE: Record<string, { icon: (p: LucideProps) => ReactNode; tone: string; word: string }> = {
  draft: { icon: CircleDot, tone: QUIET, word: 'Draft' },
  queued: { icon: Layers, tone: QUIET, word: 'Up next' },
  pending: { icon: Hourglass, tone: QUIET, word: 'Pending' },
  doing: { icon: Turning, tone: 'bg-success text-accent-fg', word: 'Doing' },
  waiting: { icon: Hand, tone: 'bg-warning text-accent-fg', word: 'Your turn' },
  later: { icon: Clock, tone: QUIET, word: 'Later' },
  blocked: { icon: Hourglass, tone: QUIET, word: 'Waiting on' },
  done: { icon: Check, tone: QUIET, word: 'Done' },
  discarded: { icon: X, tone: QUIET, word: 'Discarded' },
  failed: { icon: X, tone: 'bg-danger text-accent-fg', word: 'Failed' },
};
/** "Failed: <the checker's one line>" for a done task whose evidence says FAIL, else null. */
export const failedLine = (evidence: string | null | undefined, title?: string | null): string | null => {
  const o = taskOutcome(evidence, title);
  if (o.verdict !== 'FAIL') return null;
  const line = o.rest.split('\n')[0].trim();
  return line ? `Failed: ${line}` : 'Failed';
};
export type Lookable = {
  state: string;
  waiting?: { on: string } | null;
  turns?: unknown[] | null;
  acting?: string | null;
  block_reason: string | null;
  hold_reason: string | null;
  evidence?: string | null;
  title?: string;
};
/** The task's look, the same everywhere: a draft is a Draft whatever turn it carries; the hand only when the viewer is needed (their
 *  turn on top; any person's when no viewer is given); another person's turn reads as Waiting on, other waits as queued or blocked. */
export const look = (t: Lookable, viewer?: string | null) => {
  const open = !['done', 'discarded'].includes(t.state);
  const persons = !!t.turns?.length && isPersonKey(t.acting);
  const others = persons && !!viewer && t.acting !== viewer;
  const later = open && t.waiting?.on === 'later';
  const onFounder = open && !others && !later && (t.waiting?.on === 'founder' || persons);
  const blocked = open && (others || (t.state !== 'queued' && !!(t.waiting || t.block_reason)));
  const failed = t.state === 'done' && failedLine(t.evidence, t.title) !== null;
  const key = t.state === 'draft' ? 'draft' : later ? 'later' : onFounder ? 'waiting' : blocked ? 'blocked' : failed ? 'failed' : t.state;
  return STATE[key] ?? { icon: CircleDot, tone: QUIET, word: t.state };
};

/** Another task's state pill, from the TaskLook its row carries. */
export function TaskState({ t }: { t: Lookable }) {
  const me = useMe();
  const s = look(t, me);
  return (
    <span
      className={`mr-1.5 inline-flex h-4 items-center gap-1 rounded-sm px-1.5 align-text-bottom text-xs leading-none font-medium ${s.tone}`}
    >
      <s.icon size={10} strokeWidth={3} />
      {s.word}
    </span>
  );
}

/** A person's turn is on top: the task waits on them, whatever its owner's state. */
const personsTurn = (t: Task) => !!t.turns?.length && isPersonKey(t.acting);

/** Open work by what it is doing: doing, then held, then queued; a task goes in the first group that has it. */
const waits = (t: Task) => !!(t.waiting || t.block_reason || t.hold_reason) || personsTurn(t);
const GROUPS: { title: string; has: (t: Task) => boolean }[] = [
  { title: 'Doing', has: (t) => t.state === 'doing' && !waits(t) },
  { title: 'Waiting', has: waits },
  { title: 'Up next', has: () => true },
];
/** `items` in those groups, in their order, empty ones too. */
export const grouped = <T extends Task>(items: readonly T[]): { title: string; items: T[] }[] =>
  GROUPS.reduce<{ title: string; items: T[] }[]>((out, g) => {
    const taken = new Set(out.flatMap((o) => o.items));
    out.push({ title: g.title, items: items.filter((t) => !taken.has(t) && g.has(t)) });
    return out;
  }, []);
