// How a chat's lines are grouped into rows: only inside one part (chat.page), so an older page landing above never changes a row
// already drawn. In a part a task is one card; between two things said, the cards are one block and the steps one line under it.
import { foldTurns, mergeRestarts, type TimelineEntry, type TurnRecord } from '#src/chat.ts';
import { drawsNothing, taskRuns, type ChatRow, type TaskCard, type TaskEvent } from '#src/chat-runs.ts';

const partOf = (e: TimelineEntry): number | undefined =>
  e.kind === 'message' ? e.message.part : e.kind === 'item' ? e.item.part : undefined;

/** The entries cut where their part changes; a line with no part of its own (a run asked) stays in the part before it. */
export function byPart(entries: TimelineEntry[]): TimelineEntry[][] {
  const parts: TimelineEntry[][] = [];
  let at: number | undefined;
  for (const e of entries) {
    const p = partOf(e) ?? at;
    if (!parts.length || p !== at) parts.push([]);
    at = p;
    parts.at(-1)!.push(e);
  }
  return parts;
}

const isCard = (r: ChatRow): r is TaskCard => 'events' in r;
const isRecord = (r: ChatRow): r is TurnRecord => !isCard(r) && r.kind === 'record';
/** A line that draws nothing: it goes before the block, so the block goes on. */
const quiet = (r: ChatRow) => !isCard(r) && !isRecord(r) && drawsNothing(r);
/** A resume (not a move's): kept in the steps' line at its place. */
const inside = (r: ChatRow) => !isCard(r) && r.kind === 'item' && !!r.item.session?.resumed && r.item.session.cause !== 'move';
/** A line that ends a block: anything drawn that is not a card, the steps, or a line kept in them. */
const said = (r: ChatRow) => !isCard(r) && !isRecord(r) && !quiet(r) && !inside(r);

/** Two restarts with only quiet lines between them are one line naming both; a compaction stays its own line. */
function mergedRestarts(rows: ChatRow[]): ChatRow[] {
  const out: ChatRow[] = [];
  for (const r of rows) {
    let i = out.length - 1;
    while (i >= 0 && quiet(out[i])) i--;
    const m = i >= 0 && !(inside(out[i]) && !inside(r)) ? mergeRestarts(out[i], r) : null;
    if (m) out[i] = m;
    else out.push(r);
  }
  return out;
}

/** Each task in the first card of the part it is in, which takes its later changes; a card left with no task goes. */
function oneCardPerTask(rows: ChatRow[]): ChatRow[] {
  const cardOf = new Map<string, number>();
  const taken = new Map<number, TaskEvent[]>();
  rows.forEach((r, i) => {
    if (!isCard(r)) return;
    for (const e of r.events) {
      const card = cardOf.get(e.id) ?? i;
      cardOf.set(e.id, card);
      taken.set(card, [...(taken.get(card) ?? []), e]);
    }
  });
  return rows.flatMap((r, i): ChatRow[] => {
    if (!isCard(r)) return [r];
    const events = taken.get(i);
    return events ? [{ ...r, events }] : [];
  });
}

const joinRecords = (a: TurnRecord, b: TurnRecord, between: ChatRow[]): TurnRecord => ({
  ...a,
  items: [...a.items, ...b.items],
  until: b.until,
  steps: a.steps + b.steps,
  inside: [
    ...(a.inside ?? []),
    ...between.map((row) => ({ before: a.items.length, row })),
    ...(b.inside ?? []).map((x) => ({ ...x, before: x.before + a.items.length })),
  ],
});

/** One stretch between two things said: its quiet lines, then its cards as one, then its steps as one line, with the resumes among them. */
function block(rows: ChatRow[]): ChatRow[] {
  const quiets = rows.filter(quiet);
  const cards = rows.filter(isCard);
  const card = cards.length ? [{ id: cards[0].id, key: cards.at(-1)!.key, events: cards.flatMap((c) => c.events) } satisfies TaskCard] : [];
  const head: ChatRow[] = [];
  let rec: TurnRecord | null = null;
  let held: ChatRow[] = [];
  for (const r of rows) {
    if (isRecord(r)) {
      rec = rec ? joinRecords(rec, r, held) : r;
      held = [];
    } else if (inside(r)) (rec ? held : head).push(r);
  }
  return [...quiets, ...card, ...head, ...(rec ? [rec] : []), ...held];
}

/** One part's rows: blocks between the things said. */
function partRows(rows: ChatRow[]): ChatRow[] {
  const out: ChatRow[] = [];
  let run: ChatRow[] = [];
  for (const r of rows) {
    if (!said(r)) {
      run.push(r);
      continue;
    }
    out.push(...block(run), r);
    run = [];
  }
  return [...out, ...block(run)];
}

/** The rows a chat draws from its entries, each part on its own. */
export function chatRows({
  entries,
  agent,
  me,
  nameOf,
}: {
  entries: TimelineEntry[];
  agent: string;
  me: string;
  nameOf: (key: string) => string;
}): ChatRow[] {
  return byPart(entries).flatMap((part) => {
    const turns = foldTurns(part);
    const runs = taskRuns({ entries: turns, agent, me, nameOf });
    const cards = oneCardPerTask(runs);
    return partRows(mergedRestarts(cards));
  });
}
