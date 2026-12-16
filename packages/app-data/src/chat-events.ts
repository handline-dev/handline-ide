// The `chat` topic as cache edits on an agent's chat pages: a line the page lists takes the place of the line with its id, or is added
// when it is new (a message in place of the optimistic row this person's send made); a removed line leaves; the working line is set.
import type { ChatLine, ChatLineRemoved, ChatMessage, Event as WireEvent, Methods, Task, Working } from '@handline/client';
import type { InfiniteData } from '@tanstack/react-query';
import { edit, type Ctx } from '#src/cache.ts';
import { qk } from '#src/reads.ts';
import { reread } from '#src/reread.ts';

export type ChatPage = Methods['chat.page']['result'];
export type ChatPages = InfiniteData<ChatPage>;
export const NOT_WORKING: Working = { turn_running: false, line: null, since: null };

/** A row the person's own send put in the cache and the daemon has not numbered yet. */
export const isProvisional = (m: ChatMessage) => m.id < 0;

export const mapChat = (data: ChatPages, f: (page: ChatPage, index: number) => ChatPage): ChatPages => ({
  ...data,
  pages: data.pages.map(f),
});
export const patchMessage = (data: ChatPages, id: number, patch: Partial<ChatMessage>) =>
  mapChat(data, (p) => ({ ...p, messages: p.messages.map((m) => (m.id === id ? { ...m, ...patch } : m)) }));

/** The rows of `tasks` in place of those with their ids, the others added. */
export const withTasks = (rows: Task[], tasks: readonly Task[]): Task[] => {
  const by = new Map(tasks.map((t) => [t.id, t]));
  return [...rows.map((t) => by.get(t.id) ?? t), ...tasks.filter((t) => !rows.some((r) => r.id === t.id))];
};

/** The message as the pages take it: in place if known, in place of this person's waiting row if it is that send, else last of the
 * newest page. Of two sends with the same text the older goes first, so it is the older row's. */
function takeMessage(pages: ChatPages, m: ChatMessage, me: string): ChatPages {
  const known = pages.pages.some((p) => p.messages.some((x) => x.id === m.id));
  const mine = (x: ChatMessage) => isProvisional(x) && x.state !== 'failed' && x.from === me && x.body === m.body;
  // Only a message newer than every one here can be a send just made: an older one told again never takes its row.
  const isNew = pages.pages.every((p) => p.messages.every((x) => x.id < m.id));
  const waiting = isNew ? pages.pages.flatMap((p) => p.messages.filter(mine)).map((x) => x.id) : [];
  const at = known ? m.id : waiting.length ? Math.max(...waiting) : null;
  if (at !== null) return mapChat(pages, (p) => ({ ...p, messages: p.messages.map((x) => (x.id === at ? m : x)) }));
  return mapChat(pages, (p, i) => (i === 0 ? { ...p, messages: [...p.messages, m] } : p));
}

function takeLine(pages: ChatPages, line: ChatLine, me: string): ChatPages {
  let next = line.message ? takeMessage(pages, line.message, me) : pages;
  const item = line.item;
  if (item)
    next = next.pages.some((p) => p.items.some((y) => y.id === item.id))
      ? mapChat(next, (p) => ({ ...p, items: p.items.map((y) => (y.id === item.id ? item : y)) }))
      : mapChat(next, (p, i) => (i === 0 ? { ...p, items: [...p.items, item] } : p));
  const tasks = line.tasks;
  return tasks?.length ? mapChat(next, (p, i) => (i === 0 ? { ...p, tasks: withTasks(p.tasks, tasks) } : p)) : next;
}

function dropLine(pages: ChatPages, { message, item }: ChatLineRemoved): ChatPages {
  const holds = pages.pages.some((p) => p.messages.some((m) => m.id === message) || p.items.some((i) => i.id === item));
  if (!holds) return pages;
  return mapChat(pages, (p) => ({
    ...p,
    messages: message == null ? p.messages : p.messages.filter((m) => m.id !== message),
    items: item == null ? p.items : p.items.filter((i) => i.id !== item),
  }));
}

export function chatEvent({ qc, d, me }: Ctx, e: WireEvent): void {
  const agent = e.agent;
  if (!agent) return;
  // A seat's record of a task is read again whole: it holds only that hire, which the event does not say.
  const step = e.type === 'chat.line' && (e.data as unknown as ChatLine).item;
  if (step || e.type === 'chat.working') reread(qc, { queryKey: qk.workOf(d, agent) });
  const key = qk.chatPage(d, agent);
  if (e.type === 'chat.line') {
    const line = e.data as unknown as ChatLine;
    edit<ChatPages>({ qc, key, fn: (data) => takeLine(data, line, me), cursor: e.cursor });
  } else if (e.type === 'chat.line_removed') {
    const gone = e.data as unknown as ChatLineRemoved;
    edit<ChatPages>({ qc, key, fn: (data) => dropLine(data, gone), cursor: e.cursor });
  } else if (e.type === 'chat.working') {
    const working = e.data as unknown as Working;
    edit<ChatPages>({ qc, key, fn: (data) => mapChat(data, (p, i) => (i === 0 ? { ...p, working } : p)), cursor: e.cursor });
  }
}
