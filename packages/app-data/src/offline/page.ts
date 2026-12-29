// The offline door's copy of a chat as chat.page's page, and how it is laid over the lines the app already holds.
import type { ChatMessage, OfflineChat, OfflineRow, OfflineSay, TranscriptItem } from '@handline/client';
import { mapChat, NOT_WORKING, type ChatPage, type ChatPages } from '#src/chat-events.ts';

const iso = (seconds: number) => new Date(seconds * 1000).toISOString().replace('.000Z', 'Z');

/** The daemon's item ids (transcript.ItemID): the second, the source and the row's number in it. */
const REPLY = 0;
const TOOL = 3;
const itemId = (at: number, source: number, n: number) => at * 1_000_000 + source * 100_000 + (n % 100_000);

function messageOf(s: OfflineSay): ChatMessage {
  const at = iso(s.ts);
  return {
    id: s.id,
    at,
    state_at: at,
    from: s.from,
    to: s.to,
    state: s.state,
    landing: s.state === 'queued' || s.state === 'typed' ? s.state : 'delivered',
    sending_reason: null,
    body: s.body,
    delivered_at: null,
    typed_at: null,
    landed_at: null,
    parent: null,
    kind: 'say',
    tasks: [],
  };
}

type Body = {
  text?: string;
  parent?: string;
  tool_use?: { id: string; tool: string; input?: Record<string, unknown> };
  tool_result?: { tool_use_id: string; ok?: boolean; added?: number; removed?: number };
};

/** The inputs a tool call is named by, the first it has (turns.ToolText). */
const ASKED = ['command', 'file_path', 'path', 'pattern', 'url', 'query', 'description', 'prompt'];

function asked(input: Record<string, unknown>): string {
  const text = ASKED.map((k) => input[k]).find((v): v is string => typeof v === 'string' && v !== '') ?? '';
  const line = text.split('\n').find((l) => l.trim() !== '') ?? '';
  return [...line].slice(0, 200).join('');
}

function parsed(row: OfflineRow): Body {
  try {
    return JSON.parse(row.body) as Body;
  } catch {
    return {};
  }
}

/** A request that never reached: the chat does not draw it (the daemon's neverReached). */
const NEVER_REACHED = ['denied', 'withdrawn', 'replaced'];

function itemsOf(rows: OfflineRow[]): TranscriptItem[] {
  const read = rows.map((row) => ({ row, body: parsed(row) }));
  const results = new Map(read.flatMap(({ body }) => (body.tool_result ? [[body.tool_result.tool_use_id, body.tool_result]] : [])));
  const calls = new Map(
    read.flatMap(({ row, body }) => (body.tool_use ? [[body.tool_use.id, itemId(row.at, TOOL, row.seq)] as const] : [])),
  );
  return read.flatMap(({ row, body }): TranscriptItem[] => {
    const at = iso(row.at);
    const parent = body.parent ? calls.get(body.parent) : undefined;
    const under = parent === undefined ? {} : { parent };
    // A subagent's own text is no item, and its step is none either when the call that started it is before the copy's rows.
    if (body.parent && parent === undefined) return [];
    if (row.kind === 'text')
      return body.parent ? [] : [{ id: itemId(row.at, REPLY, row.seq * 2), at, kind: 'reply', text: body.text ?? '' }];
    if (row.kind === 'thinking') return [{ id: itemId(row.at, TOOL, row.seq), at, kind: 'thinking', ...under }];
    const use = body.tool_use;
    if (row.kind !== 'tool_use' || !use) return [];
    const result = results.get(use.id);
    const description = use.input?.description;
    return [
      {
        id: itemId(row.at, TOOL, row.seq),
        at,
        kind: 'tool',
        tool: use.tool,
        text: asked(use.input ?? {}),
        ...(typeof description === 'string' && description ? { description } : {}),
        ...(result?.ok === false ? { failed: true } : {}),
        ...(result?.added || result?.removed ? { added: result.added ?? 0, removed: result.removed ?? 0 } : {}),
        ...under,
      },
    ];
  });
}

export const pageOfCopy = (copy: OfflineChat): ChatPage => ({
  messages: copy.says.filter((s) => !NEVER_REACHED.includes(s.state)).map(messageOf),
  items: itemsOf(copy.transcript),
  tasks: [],
  from: null,
  before: null,
  more: false,
  working: NOT_WORKING,
  wrote_at: null,
  cursor: 0,
});

type Line = { id: number; at: string };

/** When the lines the daemon gave were written; one waiting on this device (a negative id) is none of them. */
const times = (lines: Line[]) => lines.filter((l) => l.id > 0).map((l) => Date.parse(l.at));

/** Whether the pages hold a line of the daemon's newer than any of the copy's. */
export function heldNewer(held: ChatPages, copy: ChatPage): boolean {
  const newest = (lines: Line[]) => Math.max(-Infinity, ...times(lines));
  return newest(held.pages.flatMap((p) => [...p.messages, ...p.items])) > newest([...copy.messages, ...copy.items]);
}

/** The pages with the copy's lines they do not hold, from the time of their oldest line on; a line held is never replaced. */
export function withCopy(held: ChatPages, copy: ChatPage): ChatPages {
  const lines = held.pages.flatMap((p) => [...p.messages, ...p.items]);
  const at = times(lines);
  const oldest = at.length ? Math.min(...at) : -Infinity;
  const fresh = <R extends { id: number; at: string }>(rows: R[], have: R[]) => {
    const ids = new Set(have.map((r) => r.id));
    return rows.filter((r) => !ids.has(r.id) && !(Date.parse(r.at) < oldest));
  };
  const messages = fresh(
    copy.messages,
    held.pages.flatMap((p) => p.messages),
  );
  const items = fresh(
    copy.items,
    held.pages.flatMap((p) => p.items),
  );
  return mapChat(held, (p, i) => (i === 0 ? { ...p, messages: [...p.messages, ...messages], items: [...p.items, ...items] } : p));
}
