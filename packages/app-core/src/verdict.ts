import type { TaskDetail } from '@handline/client';
import { isPerson } from '#src/chat.ts';

/** The person's answer to the newest Ready and when it was given, or null: while it waits, or when no answer of theirs is in the
 * timeline (an automatic OK). Only an answer gives back the turn a Ready puts on. */
export function verdictOf(t: Pick<TaskDetail, 'review' | 'timeline'>, me: string): { ok: boolean; at: string } | null {
  const r = t.review;
  if (!r || r.ready || r.auto || (!r.ok && !r.redo)) return null;
  const pop = t.timeline.find(
    (e) => e.kind === 'turn' && e.turn === 'pop' && Date.parse(e.at) >= Date.parse(r.at) && isPerson(e.who.split('→')[0]?.trim() ?? '', me),
  );
  return pop ? { ok: r.ok, at: pop.at } : null;
}
