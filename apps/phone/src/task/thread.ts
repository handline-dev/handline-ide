// A task as its screen lays it out: what it asks the person on top, what came before that, and what was said and decided since.
import { isPerson } from '@handline/app-core/shared';
import { activityOf, foundersTurn, openAsks, verdictOf, withOpenTurn, type ActivityItem } from '@handline/app-core/tasks';
import type { PendingVerdict } from '@handline/app-data';
import type { Comment, TaskDetail } from '@handline/client';

export interface Asked {
  /** Who asks. */
  who: string;
  at: string;
  /** The comment it is asked in; none for a draft's brief or a turn passed with no comment. */
  comment: Comment | null;
  words: string;
  /** The result it asks to approve, with what it changes. */
  review: TaskDetail['review'];
}
export type ThreadItem = ActivityItem & {
  /** The person's answer to a result. */
  verdict?: { ok: boolean };
};

const near = (a: string, b: string) => Math.abs(Date.parse(a) - Date.parse(b)) < 5000;
const byTime = (a: { at: string }, b: { at: string }) => Date.parse(a.at) - Date.parse(b.at);
const ends = (who: string) => who.split('→').map((x) => x.trim());

/** What the task asks `me` now, else the last thing they answered; null for a task that never asked them anything. */
export function askedOf(t: TaskDetail, me: string): Asked | null {
  const { review } = t;
  const inComment = (id: number | null | undefined, rest: Omit<Asked, 'comment'>): Asked => {
    const comment = t.comments.find((c) => c.id === id) ?? null;
    return comment ? { ...rest, who: comment.author, at: comment.at, comment, words: comment.text } : { ...rest, comment };
  };
  const result = review && !review.auto ? inComment(review.comment, { who: t.to, at: review.at, words: '', review }) : null;
  if (review?.ready && result) return result;
  const turn = foundersTurn(t, me) ? t.turns?.at(-1) : undefined;
  // A command's turn is answered on the command itself, in the thread.
  if (turn && turn.on_pass !== 'run') return inComment(turn.comment, { who: turn.by, at: turn.since, words: turn.ask, review: null });
  const questions = t.comments.filter((c) => c.to && isPerson(c.to, me) && !isPerson(c.author, me));
  const question = (c: Comment | undefined) => (c ? inComment(c.id, { who: c.author, at: c.at, words: c.text, review: null }) : null);
  const waiting = openAsks(t, me).at(-1);
  if (waiting && questions.length) return question(questions.findLast((c) => near(c.at, waiting.at)) ?? questions.at(-1));
  if (t.state === 'draft') return { who: t.from, at: t.created, comment: null, words: t.body, review: null };
  const passed = passedOf(t, me);
  if (result || passed) return !result || (passed && Date.parse(passed.at) > Date.parse(result.at)) ? passed : result;
  // Only where nothing else was asked: a comment that names them is as often news.
  const mine = t.comments.findLast((c) => isPerson(c.author, me));
  return question(questions.findLast((c) => mine && Date.parse(c.at) < Date.parse(mine.at)));
}

/** The last turn `me` was given and answered, with its question as it read then: an agent can ask anew over an open turn. */
function passedOf(t: TaskDetail, me: string): Asked | null {
  const runs = t.timeline.filter((e) => e.kind === 'run');
  const push = t.timeline.findLast(
    (e) =>
      e.kind === 'turn' &&
      e.turn === 'push' &&
      isPerson(ends(e.who)[1] ?? '', me) &&
      (e.comment != null || !runs.some((r) => near(r.at, e.at))),
  );
  if (!push) return null;
  const { decided } = t;
  const last = decided && Date.parse(decided.at) >= Date.parse(push.at) ? decided : null;
  const anew = last?.ask && t.comments.findLast((c) => c.text === last.ask && Date.parse(c.at) <= Date.parse(last.at));
  const comment = anew || (t.comments.find((c) => c.id === push.comment) ?? null);
  if (comment) return { who: comment.author, at: comment.at, comment, words: comment.text, review: null };
  return { who: ends(push.who)[0] ?? '', at: push.at, comment: null, words: last?.ask || push.text, review: null };
}

type Read = { me: string; nameOf: (key: string) => string };

/** Who gave the task to whom, with its brief: the first line of what happened on it. */
function given(t: TaskDetail, { me, nameOf }: Read): ThreadItem {
  const hands = [
    ...t.timeline
      .filter((e) => e.kind === 'handoff' || (e.kind === 'turn' && e.turn === 'push'))
      .map((e) => ({ at: e.at, from: ends(e.who)[0] ?? '' })),
    ...(t.assignments ?? []).filter((a) => a.what === 'assignee'),
  ]
    .filter((h) => !isPerson(h.from, me))
    .sort(byTime);
  const to = nameOf(hands[0]?.from || t.to);
  const by = isPerson(t.from, me) ? 'You' : nameOf(t.from);
  const line = by === to ? `${by} opened it` : `${by} gave it to ${to}`;
  return { kind: 'event', icon: 'Send', at: t.created, who: t.from, line, names: [by, to], note: t.body, comment: null, edited: false };
}

/** The answer to the newest result, drawn as the person's own line, with their words when they gave any. */
function decided(items: ActivityItem[], t: TaskDetail, { me, pending }: { me: string; pending?: PendingVerdict }): ThreadItem[] {
  const read = verdictOf(t);
  const told = read && t.decided && near(t.decided.at, read.at) ? t.decided : null;
  if (!read || (told && !told.verdict)) {
    if (!pending) return items;
    const said = { kind: 'comment', at: pending.at, who: me, line: '', note: pending.said, comment: null, edited: false } as const;
    return [...items, { ...said, verdict: { ok: pending.ok } }];
  }
  const verdict = { ok: read.ok };
  const own = (i: ActivityItem) => i.kind === 'comment' && isPerson(i.who, read.by) && near(i.at, read.at);
  const words = told?.answer === '' ? undefined : items.findLast(own);
  if (words) return items.map((i) => (i === words ? { ...i, verdict } : i));
  const row: ThreadItem = { kind: 'comment', at: read.at, who: read.by, line: '', note: '', comment: null, edited: false, verdict };
  const next = items.findIndex((i) => Date.parse(i.at) > Date.parse(read.at) || (i.icon === 'UserRound' && near(i.at, read.at)));
  return next < 0 ? [...items, row] : [...items.slice(0, next), row, ...items.slice(next)];
}

/** The ask as a line of the thread, for one that is no comment of its own (a turn passed, a draft's brief). */
const lineOf = (a: Asked): ThreadItem => ({
  kind: 'comment',
  at: a.at,
  who: a.who,
  line: '',
  note: a.words,
  comment: a.comment?.id ?? null,
  edited: false,
});

/** What was said and done on the task, cut at its ask: the ask is a line of its own, between `earlier` and `since`. */
export function threadOf(t: TaskDetail, { me, nameOf, pending }: Read & { pending?: PendingVerdict }) {
  const asked = askedOf(t, me);
  const { items: read, open } = withOpenTurn(activityOf({ comments: t.comments, timeline: t.timeline, me, nameOf }), t, { me, nameOf });
  const items = decided(read, t, { me, pending });
  const run = open?.kind === 'run' ? open : undefined;
  const first = given(t, { me, nameOf });
  // The daemon tells the delivery of the brief as a request of its own: the same line again.
  const again = items.findIndex((i) => i.line === first.line && near(i.at, first.at));
  const rest = items.filter((_, i) => i !== again);
  if (!asked) return { asked, ask: null, run, earlier: [], since: [{ ...first, note: '' }, ...rest] }; // its brief is above it
  if (t.state === 'draft' && !asked.comment) return { asked, ask: lineOf(asked), run, earlier: [], since: rest };
  const own = (i: ThreadItem) => (asked.comment ? i.comment === asked.comment.id : i.turn === 'push' && i.at === asked.at);
  const at = rest.findIndex(own);
  const cut = at < 0 ? rest.filter((i) => Date.parse(i.at) <= Date.parse(asked.at)).length : at;
  // A command that still waits is never folded away.
  const before = rest.slice(0, cut).filter((i) => i !== run);
  const since = rest.slice(cut).filter((i) => !own(i) && i !== run);
  const ask = at >= 0 && rest[at].kind === 'comment' ? rest[at] : lineOf(asked);
  return { asked, ask, run, earlier: [first, ...before], since: run ? [run, ...since] : since };
}

/** An event's line cut at the names in it, which are drawn bold. */
export function namesIn(line: string, names: readonly string[] = []): { text: string; name: boolean }[] {
  const known = ['You', ...names].filter(Boolean).map((n) => n.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'));
  const cut = new RegExp(`(?<![\\w.-])(${known.join('|')})(?![\\w-])`);
  return line
    .split(cut)
    .map((text, i) => ({ text, name: i % 2 === 1 }))
    .filter((x) => x.text);
}
