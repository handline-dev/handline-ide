// How the chat's lines become what is drawn: task notices and task changes heard live gathered into task cards, each task in one card
// only; and which lines draw nothing at all. A task comment is a row of its task's card, never talk: it is read and answered in the task.
import type { TranscriptItem } from '@handline/client';
import { isPerson, unblockedStart, type TimelineEntry, type TurnRecord } from '#src/chat.ts';

/** `start`: a task this agent was given, by its maker or handed on by its holder; `comment`: a comment on it, its detail "Who: first line";
 * `alongside`: work on it beside the agent's own (a seat of it), its detail `started`, or how it ended (`done`, `handed_off`, `discarded`). */
export type TaskEventKind = 'add' | 'edit' | 'done' | 'handoff' | 'discard' | 'start' | 'comment';
export type TaskEvent = {
  key: string;
  kind: TaskEventKind;
  id: string;
  title: string;
  detail: string;
  before?: string;
  after?: string;
  /** The chat line it was drawn from (`item:<id>`), when it is not a message's. */
  line?: string;
  /** When it happened: shown under the card on hover. */
  at?: string;
  /** Who the task was given or handed to, for a made or handed task: matches a live change with its notice. */
  to?: string;
  /** The task comment it is, by id: the same comment heard live and read from the chat is one row. */
  comment?: number | null;
  /** The agent's own words to the person about the task (task.new say), drawn apart from the card's change line. */
  said?: string;
};

/** A run of task rows as one card. `id`, its React key, names the line before it, so the card changes in place as rows join or give way to
    their notice; with none, its first event, so an older page's top card is another card; `key` names its newest notice, so the reader's line is found again when an older page lands. */
export type TaskCard = { id: string; key: string; events: TaskEvent[] };
export type ChatRow = TimelineEntry | TurnRecord | TaskCard;

/** Who a message the daemon typed on a schedule is from. */
export const SCHEDULE_SENDER = 'schedule';
/** A scheduled message's own words: the daemon types `[schedule <cron>] <message>`, and the chat shows the message. */
export const scheduledText = (body: string): string => body.replace(/^\[schedule [^\]]*\]\s*/, '');

/** Whether a line draws nothing (a session a move started, an empty item or message): the chat line's own rules, so a run of task cards
 * is not cut by a line nobody sees. Which messages are in the chat at all is the daemon's (chat.messages). */
const moved = (i: Pick<TranscriptItem, 'account_moved' | 'move_failed' | 'tool_moved'>) =>
  !!(i.account_moved || i.move_failed || i.tool_moved);
/** A question the agent asked and got its answer to: one quiet line where it was asked. */
export const answeredQuestion = (i: { kind: string; open?: boolean; prompt?: { kind: string } }) =>
  i.kind === 'prompt' && !i.open && i.prompt?.kind === 'question';
const said = (i: TranscriptItem) => i.kind === 'bash' || moved(i) || answeredQuestion(i);

export function drawsNothing(e: TimelineEntry): boolean {
  if (e.kind === 'item')
    return (
      e.item.session?.cause === 'move' || // the move's own line says it
      (e.item.task_comment ? !e.item.task_comment.text.trim() : !e.item.session && !e.item.text && !e.item.lines && !said(e.item))
    );
  if (e.kind === 'proposal') return false;
  // A message typed on a schedule is a quiet line: it is why the agent took a turn nobody asked for, and the list of schedules opens on it.
  if (e.message.from === SCHEDULE_SENDER) return !scheduledText(e.message.body).trim();
  const text = e.message.parts ? e.message.parts.some((p) => 'text' in p && p.text.trim()) : !!e.message.body;
  return !text && !(e.message.attachments ?? []).some((a) => a.mime.startsWith('image/'));
}

/** A task this agent gave or handed another agent, or one another agent gave or handed it, said as a message (kind task): drawn as the task, not as talk. */
const taskNotice = (e: TimelineEntry | TurnRecord, agent: string, me: string) => {
  if (e.kind !== 'message' || e.message.kind !== 'task' || !e.message.tasks.length) return false;
  return e.message.from === agent ? !isPerson(e.message.to, me) : e.message.to === agent && !isPerson(e.message.from, me);
};

/** This agent's say to the person about a task it opened (task.new say): one line of that task's card, not talk. A reply carries its task too,
 * so it has a parent and stays talk. */
const cardSay = (e: TimelineEntry | TurnRecord, agent: string, me: string) => {
  if (e.kind !== 'message' || e.message.kind !== 'say') return false;
  const m = e.message;
  return m.from === agent && isPerson(m.to, me) && m.parent === null && m.tasks.length === 1;
};

/** A comment's line on its task's row: its first line. */
export const commentLine = (text: string): string => `Commented: ${text.trim().split('\n')[0]}`;

/** Whether a notice says a task was handed on, or made and given. */
const noticeKind = (body: string) => (/^T\d+\s+handed\b/i.test(body) ? 'handoff' : 'add');

/** The entries, with each run of task notices gathered into one card's rows. */
export function taskRuns({
  entries,
  agent,
  me,
  nameOf,
  live = [],
}: {
  entries: (TimelineEntry | TurnRecord)[];
  agent: string;
  me: string;
  nameOf: (key: string) => string;
  live?: TaskEvent[];
}): ChatRow[] {
  const out: ChatRow[] = [];
  // Task changes heard while the chat is open go in by their time, joining a card next to them, so they scroll up as talk goes on.
  // A task made and given, or handed on, arrives twice, live and as the notice message: the notice's row is the one kept.
  const noticed = new Set(
    entries.flatMap((e) =>
      e.kind === 'message' && taskNotice(e, agent, me)
        ? e.message.tasks.map((t) => `${noticeKind(e.message.body)}:T${t.id}:${e.message.to}`)
        : [],
    ),
  );
  const commented = new Set(
    entries.flatMap((e) => (e.kind === 'item' && e.item.task_comment?.comment != null ? [e.item.task_comment.comment] : [])),
  );
  const heard = live
    .filter((ev) => !noticed.has(`${ev.kind}:${ev.id}:${ev.to}`) && !(ev.comment != null && commented.has(ev.comment)))
    .sort((a, b) => Date.parse(a.at ?? '') - Date.parse(b.at ?? ''));
  const add = (rows: TaskEvent[], key: string) => {
    const last = out.at(-1);
    if (last && 'events' in last) {
      last.events.push(...rows);
      last.key = key;
    } else out.push({ id: last ? `tasks:after:${last.kind}:${last.id}` : `tasks:from:${rows[0].key}`, key, events: rows });
  };
  const until = (at: string) => {
    while (heard.length && Date.parse(heard[0].at ?? '') <= Date.parse(at)) {
      const ev = heard.shift()!;
      add([ev], `tasks:${ev.key}`);
    }
  };
  for (const e of entries) {
    until(e.at);
    const freed = e.kind === 'item' ? unblockedStart(e.item) : null;
    if (freed) {
      // The title is read with the task's state (TaskActivity).
      add(
        [{ key: `u${e.id}`, kind: 'start', id: `T${freed.task}`, title: '', detail: freed.detail, at: e.at, line: `item:${e.id}` }],
        `tasks:u${e.id}`,
      );
      continue;
    }
    const c = e.kind === 'item' ? e.item.task_comment : undefined;
    if (c && c.text.trim()) {
      add(
        [
          {
            key: `c${e.id}`,
            kind: 'comment',
            id: `T${c.task}`,
            title: '',
            detail: commentLine(c.text),
            comment: c.comment,
            at: e.at,
            line: `item:${e.id}`,
          },
        ],
        `tasks:c${e.id}`,
      );
      continue;
    }
    if (e.kind === 'message' && cardSay(e, agent, me)) {
      const m = e.message;
      const t = m.tasks[0];
      add(
        [
          {
            key: `${m.id}:${t.id}`,
            kind: 'comment',
            id: `T${t.id}`,
            title: t.title,
            detail: '',
            said: m.body,
            at: m.at,
          },
        ],
        `tasks:${m.id}`,
      );
      continue;
    }
    if (!taskNotice(e, agent, me) || e.kind !== 'message') {
      // A line that draws nothing is kept out of the way: it goes before the card, so the run goes on.
      const last = out.at(-1);
      if (last && 'events' in last && e.kind !== 'record' && drawsNothing(e)) out.splice(out.length - 1, 0, e);
      else out.push(e);
      continue;
    }
    const m = e.message;
    // A task handed on from another holder, or a new one made and given: said in words, its icon telling which.
    const handed = noticeKind(m.body) === 'handoff';
    // Given to this agent: where its work starts, from whom.
    const got = m.to === agent;
    const rows = m.tasks.map((t) => ({
      key: `${m.id}:${t.id}`,
      kind: got ? ('start' as const) : handed ? ('handoff' as const) : ('add' as const),
      id: `T${t.id}`,
      title: t.title,
      detail: got
        ? `${handed ? 'Handed' : 'Assigned'} by ${nameOf(m.from)}`
        : handed
          ? `Handed to ${nameOf(m.to)}`
          : `Opened and assigned to ${nameOf(m.to)}`,
      at: m.at,
    }));
    add(rows, `tasks:${m.id}`);
  }
  until(new Date(8.64e15).toISOString());
  return out;
}

/** Where the rows drawn so far stand, so an older page landing above never takes a line from under the reader: each task by the event its
 * row began with, and each run of steps by the step that names it. */
type Places = { tasks: ReadonlyMap<string, string>; records: ReadonlySet<number> };
const NO_PLACES: Places = { tasks: new Map(), records: new Set() };

const eventsOf = (r: object): TaskEvent[] | null => ('events' in r && Array.isArray(r.events) ? (r.events as TaskEvent[]) : null);

/** Task cards with each task in one card only, the first it is in, which takes its later changes: a row stays where it came up and
 * changes in place; a later card left with no task goes. A task already drawn (`places`) keeps its row: what an older page says of it
 * from before is left out, as the row shows only where the task stands now. */
export function onePerTask<R extends object>(rows: R[], places: Places = NO_PLACES): R[] {
  const keys = new Set(rows.flatMap((r) => eventsOf(r)?.map((e) => e.key) ?? []));
  const cardOf = new Map<string, number>();
  const taken = new Map<number, TaskEvent[]>();
  rows.forEach((r, i) => {
    for (const e of eventsOf(r) ?? []) {
      const began = places.tasks.get(e.id);
      if (!cardOf.has(e.id) && began !== undefined && began !== e.key && keys.has(began)) continue;
      const card = cardOf.get(e.id) ?? i;
      cardOf.set(e.id, card);
      taken.set(card, [...(taken.get(card) ?? []), e]);
    }
  });
  return rows.flatMap((r, i) => {
    if (!eventsOf(r)) return [r];
    const events = taken.get(i);
    return events ? [{ ...r, events }] : [];
  });
}

/** Runs of steps under the name they were first drawn with: an older page joining one at its top would name it by its new first step. */
export function keepRecordNames<R extends object>(rows: R[], places: Places = NO_PLACES): R[] {
  if (!places.records.size) return rows;
  return rows.map((r) => {
    if (!isRecord(r) || places.records.has(r.id)) return r;
    const named = r.items.find((i) => places.records.has(i.id));
    return named ? { ...r, id: named.id } : r;
  });
}
const isRecord = (r: object): r is TurnRecord => 'kind' in r && r.kind === 'record';

/** The places of `rows` as drawn now; `was` itself when none moved, so a render that changes nothing keeps it. */
export function placesOf(rows: object[], was: Places = NO_PLACES): Places {
  const tasks = new Map<string, string>();
  for (const r of rows) for (const e of eventsOf(r) ?? []) if (!tasks.has(e.id)) tasks.set(e.id, e.key);
  const records = new Set(rows.filter(isRecord).map((r) => r.id));
  const same =
    tasks.size === was.tasks.size &&
    records.size === was.records.size &&
    [...tasks].every(([id, key]) => was.tasks.get(id) === key) &&
    [...records].every((id) => was.records.has(id));
  return same ? was : { tasks, records };
}

/** The lines each row draws, by key (`message:<id>`, `item:<id>`): what the reader has already seen is found by them. */
const linesOf = (r: ChatRow): string[] =>
  'events' in r
    ? r.events.map((e) => e.line ?? `message:${e.key.split(':')[0]}`)
    : r.kind === 'record'
      ? r.items.map((i) => `item:${i.id}`)
      : [`${r.kind}:${r.id}`];

/** The index of the last row already drawn, given the line that was last before this render (`before`); rows after it are new and fade
 * in. Infinity when that line is not among the entries (all is old), -1 when nothing is. */
export function knownUpTo(rows: ChatRow[], entries: TimelineEntry[], before: string | null): number {
  const at = rows.map(linesOf);
  for (let i = at.length - 1; i >= 0; i--) if (at[i].includes(before ?? '')) return i;
  // Not drawn: the line joined an earlier card of its task (onePerTask), so the rows that start above that line are the known ones.
  const pos = new Map(entries.map((e, n) => [`${e.kind}:${e.id}`, n]));
  const was = pos.get(before ?? '');
  if (was === undefined) return Infinity;
  for (let i = at.length - 1; i >= 0; i--) if (Math.min(...at[i].map((k) => pos.get(k) ?? Infinity)) <= was) return i;
  return -1;
}

/** A session line with nothing drawn above it marks no boundary: a chat's first start shows none. Kept while older lines are unread. */
export function dropFirstSession(entries: TimelineEntry[], { older }: { older: boolean }): TimelineEntry[] {
  if (older) return entries;
  const first = entries.findIndex((e) => !drawsNothing(e) && !(e.kind === 'item' && e.item.session));
  const head = first < 0 ? entries.length : first;
  return entries.filter((e, i) => i >= head || !(e.kind === 'item' && e.item.session));
}

/** Nothing drawn yet but session lines: the chat shows its opening headline. */
export const noMessageYet = (entries: readonly TimelineEntry[]): boolean =>
  entries.every((e) => drawsNothing(e) || (e.kind === 'item' && !!e.item.session));
