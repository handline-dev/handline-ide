// How a chat is cut into parts, as the Go daemon cuts it (reads/chatparts.go): each begins when the agent is given something, and chat.page and
// chat.locate answer whole ones.
import type { ChatMessage, TranscriptItem } from '@handline/contract';
import { badRequest } from '#src/errors.ts';

const PARTS = 8;
const STEPS = 400;
const PARENT_WORDS = 300;

interface Start {
  at: number;
  id: number;
}
interface Part extends Start {
  messages: ChatMessage[];
  items: TranscriptItem[];
}

const second = (at: string) => Math.floor(Date.parse(at) / 1000);
const before = (a: Start, b: Start) => a.at < b.at || (a.at === b.at && a.id < b.id);
const isStep = (i: TranscriptItem) => i.kind === 'tool' || i.kind === 'thinking' || i.kind === 'reply';
const stepsOf = (p: Part) => p.items.filter(isStep).length;

/** A task change is in the chat of the agent that made it; one that freed a task, in that of the agent told to go on. */
const ownLine = (i: TranscriptItem, agent: string) => !i.task_event || i.task_event.event === 'unblocked' || i.task_event.who === agent;

/** The chat of `agent` in its parts, oldest first: `sent` every message of it, `listed` those a chat lists. */
export function partsOf({
  agent,
  sent,
  listed,
  items,
  isPerson,
}: {
  agent: string;
  sent: readonly ChatMessage[];
  listed: readonly ChatMessage[];
  items: readonly TranscriptItem[];
  isPerson: (key: string) => boolean;
}): Part[] {
  const begins = (m: ChatMessage) =>
    m.to === agent && (isPerson(m.from) || m.kind === 'task') && (m.landing !== 'withdrawn' || !!m.typed_at || !!m.landed_at);
  const parts = [{ at: -Infinity, id: 0 }, ...sent.filter(begins).map((m) => ({ at: second(m.at), id: m.id }))]
    .sort((a, b) => (before(a, b) ? -1 : 1))
    .map((s): Part => ({ ...s, messages: [], items: [] }));
  const at = (time: string) => parts.filter((p) => p.at <= second(time)).at(-1)!;
  const ofMessage = (m: ChatMessage) => parts.find((p) => p.id === m.id) ?? at(m.at);
  const words = new Map(sent.map((m) => [m.id, [...m.body].slice(0, PARENT_WORDS).join('')]));
  for (const m of [...listed].sort((a, b) => second(a.at) - second(b.at) || a.id - b.id)) {
    const p = ofMessage(m);
    const parent = m.parent == null ? '' : words.get(m.parent);
    p.messages.push({ ...m, part: p.id, ...(parent ? { parent_text: parent } : {}) });
  }
  const line = new Map(sent.map((m) => [m.id, m]));
  for (const i of items.filter((x) => ownLine(x, agent))) {
    const asked = i.kind === 'bash' && i.request != null ? line.get(i.request) : undefined;
    const p = asked ? ofMessage(asked) : at(i.at);
    p.items.push({ ...i, part: p.id });
  }
  return parts;
}

/** The last part of a page that goes from part `i` by `way`: whole ones, up to `limit` with a line in them or until they hold `steps` steps. */
function take({ parts, i, way, limit, steps }: { parts: Part[]; i: number; way: 1 | -1; limit: number; steps: number }): number {
  let last = i - way;
  let taken = 0;
  let held = 0;
  for (let n = i; n >= 0 && n < parts.length; n += way) {
    const p = parts[n];
    if (p.messages.length || stepsOf(p)) {
      if (taken === limit || held >= steps) break;
      taken++;
    }
    held += stepsOf(p);
    last = n;
  }
  return last;
}

const linesOf = (parts: Part[]) => ({ messages: parts.flatMap((p) => p.messages), items: parts.flatMap((p) => p.items) });

/** chat.page's lines and cursor, of the parts before `cursor`. */
export function pageOf(all: Part[], { cursor, limit = PARTS }: { cursor?: unknown; limit?: number }) {
  let parts = all;
  if (cursor != null) {
    const m = typeof cursor === 'string' ? /^(\d+)\.(\d+)$/.exec(cursor) : null;
    if (!m) throw badRequest('before is the before of a chat.page answer', 'before');
    parts = all.filter((p) => before(p, { at: Number(m[1]), id: Number(m[2]) }));
  }
  const lo = take({ parts, i: parts.length - 1, way: -1, limit, steps: STEPS });
  const more = lo > 0;
  return {
    ...linesOf(parts.slice(lo)),
    from: more ? new Date(parts[lo].at * 1000).toISOString() : null,
    before: more ? `${parts[lo].at}.${parts[lo].id}` : null,
    more,
  };
}

/** chat.locate's lines: the part of message `id`, then older and newer ones, half of `limit` each way. */
export function aroundOf(parts: Part[], { id, limit = PARTS }: { id: number; limit?: number }) {
  const i = parts.findIndex((p) => p.messages.some((m) => m.id === id));
  const lo = take({ parts, i, way: -1, limit: Math.ceil(limit / 2), steps: STEPS / 2 });
  const hi = take({ parts, i: i + 1, way: 1, limit: Math.floor(limit / 2), steps: STEPS / 2 });
  return { ...linesOf(parts.slice(lo, hi + 1)), older: lo > 0, newer: hi < parts.length - 1 };
}

/** The numbers of the tasks these lines name. */
export function tasksNamed({ messages, items }: { messages: ChatMessage[]; items: TranscriptItem[] }): number[] {
  const ids = [
    ...messages.flatMap((m) => [...m.tasks.map((t) => t.id), m.request_task]),
    ...items.flatMap((i) => [
      i.task_event?.task,
      i.task_event?.closed_task,
      i.task_comment?.task,
      i.concurrent_work?.task_id,
      ...(i.task_batch?.tasks.map((t) => t.task) ?? []),
    ]),
  ];
  return [...new Set(ids.filter((n) => n != null))].sort((a, b) => a - b);
}
