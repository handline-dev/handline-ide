// A person's turn on a task as a screen answers it: what the comment box answers, whose turn it is, and where its row stands in the Activity.
import type { TaskDetail } from '@handline/client';
import { isPerson, isPersonKey } from '#src/chat.ts';
import type { ActivityItem } from '#src/task-activity.ts';

/** What the box answers: a comment, or the founder's turn (tied to the comment that asked). */
export type TaskReply = { id?: number; author: string; text: string; turn?: boolean };

/** The founder's turn as what the comment box answers: its question, by whoever asked. */
export function turnReply(t: TaskDetail): TaskReply | null {
  const turn = t.turns?.at(-1);
  if (!turn?.ask) return null;
  return { author: turn.by, text: turn.ask, turn: true };
}

/** The key of another person whose turn an open task is on, or null: anyone on the board may give that turn back. */
export function othersTurn(t: Pick<TaskDetail, 'state' | 'turns'>, me: string): string | null {
  const top = t.state === 'done' || t.state === 'discarded' ? undefined : t.turns?.at(-1)?.agent;
  return top && isPersonKey(top) && !isPerson(top, me) ? top : null;
}

/** The Activity with the founder's open turn found in it, from `turns` alone: the row it was passed with (its comment, or for a turn
 * passed with none the last push to them by whoever holds it back). While the comments and timeline have not caught up with `turns`,
 * the turn's own row stands in at the time it was passed. */
export function withOpenTurn(
  items: ActivityItem[],
  t: Pick<TaskDetail, 'turns'>,
  { me, nameOf }: { me: string; nameOf: (key: string) => string },
): { items: ActivityItem[]; open?: ActivityItem } {
  const turn = t.turns?.at(-1);
  if (!turn || !isPerson(turn.agent, me)) return { items };
  const toMe = (i: ActivityItem) => i.turn === 'push' && isPerson(i.turnTo ?? '', me);
  // A run proposal's turn is the run's card: its Allow or Deny is the answer. The evidence is the proposal's id as the store keeps it, in hex.
  const run = turn.on_pass === 'run' && turn.evidence ? Number.parseInt(turn.evidence, 16) : NaN;
  const open =
    (Number.isFinite(run) ? items.find((i) => i.kind === 'run' && i.proposal?.id === run) : undefined) ??
    (turn.comment != null
      ? (items.find((i) => i.kind === 'comment' && i.comment === turn.comment) ?? items.find((i) => i.comment === turn.comment))
      : items.filter((i) => toMe(i) && i.kind === 'event' && i.who.split('→')[0]?.trim() === turn.by).at(-1));
  if (open) return { items, open };
  const standIn: ActivityItem = {
    kind: 'event',
    at: turn.since,
    who: turn.by,
    icon: 'Hand',
    names: [nameOf(turn.by)],
    line: `${nameOf(turn.by)} asked you`,
    note: turn.ask ?? '',
    comment: null,
    edited: false,
    turn: 'push',
    turnTo: me,
  };
  return { items: [...items, standIn].sort((a, b) => Date.parse(a.at) - Date.parse(b.at)), open: standIn };
}

/** The person's requests on this task still open: an answer to a comment that asked them ends these. */
export const openAsks = (t: Pick<TaskDetail, 'requests'>, me: string) =>
  (t.requests ?? []).filter((r) => (r.to === 'human' || isPerson(r.to, me)) && (r.state === 'queued' || r.state === 'landed'));

/** The asks a comment answering `reply` closes: every open one, when what it answers asked `me`. */
export const answeredAsks = (t: Pick<TaskDetail, 'requests'>, reply: TaskReply | null | undefined, me: string): number[] =>
  reply?.text.includes(`<@${me}>`) ? openAsks(t, me).map((r) => r.id) : [];
