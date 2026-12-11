// The `chat` topic as cache edits: a transcript item or the working line is added as sent; a message replaces its own row,
// or the optimistic row this person's send made, or is added when it is new; a removed message leaves.
import type { ChatMessage, Event as WireEvent, TranscriptItem, Working } from '@handline/client';
import { edit, mapPages, type Ctx, type Pages } from '#src/cache.ts';
import { qk } from '#src/reads.ts';
import { reread } from '#src/reread.ts';

export interface MsgPage {
  messages: ChatMessage[];
  more: boolean;
}
export interface TrPage {
  items: TranscriptItem[];
  more: boolean;
  working: Working;
}
export const NOT_WORKING: Working = { turn_running: false, line: null, since: null };

/** A row the person's own send put in the cache and the daemon has not numbered yet. */
export const isProvisional = (m: ChatMessage) => m.id < 0;
export const patchMessage = (data: Pages<MsgPage>, id: number, patch: Partial<ChatMessage>) =>
  mapPages(data, (p) => ({ ...p, messages: p.messages.map((m) => (m.id === id ? { ...m, ...patch } : m)) }));

/** The message as a page list takes it: in place if known, in place of this person's waiting row if it is that send, else first.
 * Of two sends with the same text the older goes first, so it is the older row's. */
function takeMessage(pages: Pages<MsgPage>, m: ChatMessage, me: string): Pages<MsgPage> {
  const known = pages.pages.some((p) => p.messages.some((x) => x.id === m.id));
  const mine = (x: ChatMessage) => isProvisional(x) && x.state !== 'failed' && x.from === me && x.body === m.body;
  const waiting = pages.pages.flatMap((p) => p.messages.filter(mine)).map((x) => x.id);
  if (known) return mapPages(pages, (p) => ({ ...p, messages: p.messages.map((x) => (x.id === m.id ? m : x)) }));
  if (waiting.length) {
    const oldest = Math.max(...waiting);
    return mapPages(pages, (p) => ({ ...p, messages: p.messages.map((x) => (x.id === oldest ? m : x)) }));
  }
  return mapPages(pages, (p, i) => (i === 0 ? { ...p, messages: [m, ...p.messages] } : p));
}

export function chatEvent({ qc, d, me }: Ctx, e: WireEvent): void {
  const agent = e.agent;
  if (!agent) return;
  // A seat's record of a task is read again whole: its pages hold only that hire, which the event does not say.
  if (e.type === 'chat.transcript' || e.type === 'chat.working') reread(qc, { queryKey: qk.workOf(d, agent) });
  if (e.type === 'chat.transcript') {
    const item = e.data as unknown as TranscriptItem;
    edit<Pages<TrPage>>({
      qc,
      key: qk.transcript(d, agent),
      fn: (data) =>
        data.pages.some((x) => x.items.some((y) => y.id === item.id))
          ? // A known item changed (a run of its command block): replace it where it is.
            mapPages(data, (p) => ({ ...p, items: p.items.map((y) => (y.id === item.id ? item : y)) }))
          : mapPages(data, (p, i) => (i === 0 ? { ...p, items: [...p.items, item] } : p)),
      cursor: e.cursor,
    });
  } else if (e.type === 'chat.working') {
    const working = e.data as unknown as Working;
    edit<Pages<TrPage>>({
      qc,
      key: qk.transcript(d, agent),
      fn: (data) => mapPages(data, (p, i) => (i === 0 ? { ...p, working } : p)),
      cursor: e.cursor,
    });
  } else if (e.type === 'chat.message') {
    // The daemon sends a message only to the chats that list it.
    const m = e.data as unknown as ChatMessage;
    edit<Pages<MsgPage>>({ qc, key: qk.chatMessages(d, agent), fn: (data) => takeMessage(data, m, me), cursor: e.cursor });
  } else if (e.type === 'chat.message_removed') {
    // A message this chat was sent that it lists no more (taken back).
    const { id } = e.data as { id: number };
    edit<Pages<MsgPage>>({
      qc,
      key: qk.chatMessages(d, agent),
      fn: (data) =>
        data.pages.some((p) => p.messages.some((m) => m.id === id))
          ? mapPages(data, (p) => ({ ...p, messages: p.messages.filter((m) => m.id !== id) }))
          : data,
      cursor: e.cursor,
    });
  }
}
