import { Check, CircleAlert, CircleDot, Clock, Hand, Hourglass, Layers, LoaderCircle, Pause, X, type LucideProps } from 'lucide-react';
import { isPersonKey } from '@handline/app-core/shared';
import { useMe } from '@handline/app-react';
import { failedLine, stateKey, STATE_WORD, type Lookable } from '@handline/app-core/tasks';
import type { ReactNode } from 'react';
import type { Task } from '@handline/client';

/** Doing: a circle turning slowly, the sidebar's working agent; still when motion is reduced. */
const Turning = (p: LucideProps) => <LoaderCircle {...p} className={`spin-slow ${p.className ?? ''}`} />;

const QUIET = 'bg-surface text-muted';

/** Each state's look: its word, and its fill with the text colour on it. Green is working, yellow the person's turn, red failed; the rest are gray. */
export const STATE: Record<string, { icon: (p: LucideProps) => ReactNode; tone: string; word: string }> = {
  draft: { icon: CircleDot, tone: QUIET, word: STATE_WORD.draft },
  queued: { icon: Layers, tone: QUIET, word: STATE_WORD.queued },
  pending: { icon: Hourglass, tone: QUIET, word: STATE_WORD.pending },
  doing: { icon: Turning, tone: 'bg-success text-accent-fg', word: STATE_WORD.doing },
  waiting: { icon: Hand, tone: 'bg-warning text-accent-fg', word: STATE_WORD.waiting },
  later: { icon: Clock, tone: QUIET, word: STATE_WORD.later },
  blocked: { icon: Hourglass, tone: QUIET, word: STATE_WORD.blocked },
  done: { icon: Check, tone: QUIET, word: STATE_WORD.done },
  discarded: { icon: X, tone: QUIET, word: STATE_WORD.discarded },
  failed: { icon: X, tone: 'bg-danger text-accent-fg', word: STATE_WORD.failed },
  // A request's work, not one task's: none of it can go on.
  stopped: { icon: CircleAlert, tone: 'bg-danger text-accent-fg', word: STATE_WORD.stopped },
  paused: { icon: Pause, tone: QUIET, word: STATE_WORD.paused },
};
export { failedLine, type Lookable };

/** The task's look, the same everywhere: its state key's mark and colour. */
export const look = (t: Lookable, viewer?: string | null) => {
  const key = stateKey(t, viewer);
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
