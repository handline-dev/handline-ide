import type { TaskDetail } from '@handline/client';
import { isPersonKey } from '#src/chat.ts';
import type { ActivityItem } from '#src/task-activity.ts';

/** The answer to the newest Ready, who gave it and when, or null: while it waits, or when no answer is in the timeline (an
 * automatic OK). Only an answer gives back the turn a Ready puts on, so it is the first turn a person gave back since. */
export function verdictOf(t: Pick<TaskDetail, 'review' | 'timeline'>): { ok: boolean; at: string; by: string } | null {
  const r = t.review;
  if (!r || r.ready || r.auto || (!r.ok && !r.redo)) return null;
  const by = (e: TaskDetail['timeline'][number]) => e.who.split('→')[0]?.trim() ?? '';
  const pop = t.timeline.find((e) => e.kind === 'turn' && e.turn === 'pop' && Date.parse(e.at) >= Date.parse(r.at) && isPersonKey(by(e)));
  return pop ? { ok: r.ok, at: pop.at, by: by(pop) } : null;
}

/** The Activity row of an answer given but not yet in the task as read, as the daemon's own row will read; null once the task has it. */
export function pendingVerdictRow(
  t: Pick<TaskDetail, 'review' | 'timeline'>,
  { me, nameOf, given }: { me: string; nameOf: (key: string) => string; given?: { ok: boolean; at: string; said: string } },
): ActivityItem | null {
  if (!given || !t.review || verdictOf(t)) return null;
  const row = { at: given.at, who: me, comment: null, edited: false };
  return given.ok
    ? { ...row, kind: 'event', icon: 'UserRound', line: `You handed it to ${nameOf(t.review.land_by)}`, note: 'Approved' }
    : { ...row, kind: 'comment', line: '', note: given.said };
}

/** An answer to a Ready as every screen says it. */
export const verdictWord = (ok: boolean) => (ok ? 'Approved' : 'Sent back');

/** A Send back being written in a comment box: its button, what the empty box asks for, and who it goes to. */
export const SEND_BACK = {
  label: 'Send back',
  hint: 'What to change',
  to: (name: string) => `Send back to ${name}`,
} as const;
