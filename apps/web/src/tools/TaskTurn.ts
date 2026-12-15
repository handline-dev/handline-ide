import { isPerson, isPersonKey } from '@handline/app-core/shared';
import type { ActivityItem } from '@handline/app-core/tasks';
import type { TaskDetail } from '@handline/client';
import type { Reply } from '#src/tools/TaskComment.tsx';
import { undoSeconds } from '#src/ui/held.ts';
import { keptScroll } from '#src/ui/keptScroll.ts';

/** How long a page follows its end after the founder adds to it, past the time an answer is held for Undo: until the daemon's answer is drawn. */
const FOLLOW_MS = 10_000;
/** Ends the follow toBottom started, if any. */
let unfollow = () => {};

export const GO_TURN = 'handline:go-turn';

// Tasks whose comment box is to take the keys when the tab goes to the turn.
const typing = new Set<number>();

/** Asks the open tab of a task to go to its turn, and with `type` to put the keys in its comment box; with none open, the mark left
 * for the tab that opens. */
export function goToTurnOf(task: number, type = false) {
  keptScroll.set(`turn:${task}`, 'end');
  if (type) typing.add(task);
  setTimeout(() => window.dispatchEvent(new CustomEvent(GO_TURN, { detail: task })));
}

/** A request row's mark for the task it opens: the tab opens already at the asking comment, or at the turn when none. */
export function openAtAsk(task: number, comment?: number) {
  keptScroll.set(`ask:${task}`, comment ?? 'end');
}

/** The open tab of `task` taken to a request row's mark at once, with no scroll animation. */
export function goToAsk(task: number, at: number | 'end') {
  const box = document.querySelector(`[data-task-scroll="${task}"]`);
  if (at === 'end' && box?.querySelector('[data-turn-open]')) goToTurn(task, 'instant');
  else if (at === 'end') box?.scrollTo({ top: box.scrollHeight, behavior: 'instant' });
  else showComment(at, 'instant');
}

/** Whether the comment box of `task` was asked to take the keys; asked once. */
export const takeTyping = (task: number) => typing.delete(task);

/** The founder's turn as what the comment box answers: its question, by whoever asked. */
export function turnReply(t: TaskDetail): Reply | null {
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
  const open =
    turn.comment != null
      ? (items.find((i) => i.kind === 'comment' && i.comment === turn.comment) ?? items.find((i) => i.comment === turn.comment))
      : items.filter((i) => toMe(i) && i.kind === 'event' && i.who.split('→')[0]?.trim() === turn.by).at(-1);
  if (open) return { items, open };
  const standIn: ActivityItem = {
    kind: 'event',
    at: turn.since,
    who: turn.by,
    line: `${nameOf(turn.by)} asked you`,
    note: turn.ask ?? '',
    comment: null,
    edited: false,
    turn: 'push',
    turnTo: me,
  };
  return { items: [...items, standIn].sort((a, b) => Date.parse(a.at) - Date.parse(b.at)), open: standIn };
}

/** The task's open turn row brought into view, in the task's own tab. */
export function goToTurn(task: number, behavior: ScrollBehavior = 'smooth') {
  unfollow();
  document.querySelector(`[data-task-scroll="${task}"] [data-turn-open]`)?.scrollIntoView({ block: 'center', behavior });
}

/** Brings a comment into view and marks it for a moment. */
export function showComment(id: number, behavior: ScrollBehavior = 'smooth') {
  const el = document.querySelector(`[data-comment="${id}"]`);
  if (!el) return;
  unfollow();
  el.scrollIntoView({ block: 'center', behavior });
  el.classList.add('ring-2', 'ring-warning');
  setTimeout(() => el.classList.remove('ring-2', 'ring-warning'), 1500);
}

/** After the founder adds a comment or an answer: the page goes to its end and stays there as the entry is drawn and its readers come
 * in, until the founder scrolls or presses in it. */
export function toBottom(id: number) {
  unfollow();
  const el = document.querySelector(`[data-task-scroll="${id}"]`);
  if (!el) return;
  // One glide to the end, then pinned there: each later growth (the entry drawn, the daemon's answer, its readers) a smooth scroll of
  // its own read as the page moving in two or three steps.
  const end = () => el.scrollHeight - el.clientHeight;
  let at = end();
  el.scrollTo({ top: at, behavior: 'smooth' });
  const grown = new ResizeObserver(() => {
    if (end() === at) return;
    at = end();
    el.scrollTo({ top: at, behavior: 'instant' });
  });
  grown.observe(el);
  for (const c of el.children) grown.observe(c);
  // The jump button floats over the scroller, beside it: a press on it counts.
  const host = el.parentElement ?? el;
  const touched = ['wheel', 'touchmove', 'pointerdown', 'keydown'] as const;
  const stop = () => {
    grown.disconnect();
    clearTimeout(timer);
    for (const type of touched) host.removeEventListener(type, stop);
  };
  const timer = setTimeout(stop, undoSeconds.get() * 1000 + FOLLOW_MS);
  for (const type of touched) host.addEventListener(type, stop, { passive: true });
  unfollow = stop;
}
