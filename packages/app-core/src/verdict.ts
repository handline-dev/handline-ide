import type { TaskDetail } from '@handline/client';
import { isPerson } from '#src/chat.ts';
import type { ActivityItem } from '#src/task-activity.ts';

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

/** The Activity row of an answer given but not yet in the task as read, as the daemon's own row will read; null once the task has it. */
export function pendingVerdictRow(
  t: Pick<TaskDetail, 'review' | 'timeline'>,
  { me, nameOf, given }: { me: string; nameOf: (key: string) => string; given?: { ok: boolean; at: string; said: string } },
): ActivityItem | null {
  if (!given || !t.review || verdictOf(t, me)) return null;
  const row = { at: given.at, who: me, comment: null, edited: false };
  return given.ok
    ? { ...row, kind: 'event', line: `You handed it to ${nameOf(t.review.land_by)}`, note: 'Approved' }
    : { ...row, kind: 'comment', line: '', note: given.said };
}
