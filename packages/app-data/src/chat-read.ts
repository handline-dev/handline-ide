// What opening an agent's chat marks as read, for the PC chat and the phone's: the agent's newest message (chat.seen) and what it sent
// to the Inbox about itself.
import { useEffect, useRef, useState } from 'react';
import type { Chat } from '#src/chat.ts';
import { useAgents, useInbox } from '#src/read.ts';
import { useWrite } from '#src/write.ts';
import { useServes } from '#src/data-context.ts';
import { setReading } from '#src/reading.ts';

/** Marks the agent's newest drawn message read while the chat has the keys (`focused`); a chat on screen without them marks nothing. */
export function useChatReadMarks(agent: string, chat: Pick<Chat, 'status' | 'messages'>, { focused = true } = {}): void {
  const mark = useWrite('chat.seen', agent, { silent: true });
  // The agent's messages in front of the person leave the FOR YOU list (chat.seen); once per newest number.
  const told = useRef(0);
  const ready = useRef(false);
  useEffect(() => {
    ready.current = focused && chat.status === 'ready';
  }, [chat.status, focused]);
  useEffect(() => {
    if (!focused) return;
    setReading(agent);
    return () => setReading(null, agent);
  }, [agent, focused]);
  const seen = (up_to: number) => {
    if (!ready.current || up_to <= told.current) return;
    told.current = up_to;
    mark.mutate({ agent, up_to });
  };
  const drawn = chat.messages.filter((m) => m.from === agent && m.id > 0).reduce((n, m) => Math.max(n, m.id), 0);
  useEffect(() => {
    seen(drawn);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [drawn, chat.status, focused]);

  // Results and messages the agent sent to the Inbox are read once its chat is open, never a question that waits or a prompt.
  const inbox = useInbox();
  const read = useWrite('inbox.mark_read', undefined, { silent: true });
  const readIds = useRef(new Set<number>());
  useEffect(() => {
    if (!focused || chat.status !== 'ready') return;
    const ids = (inbox.data?.items ?? [])
      .filter((i) => i.agent === agent && !i.read && ['say', 'result', 'report'].includes(i.kind) && !readIds.current.has(i.id))
      .map((i) => i.id);
    if (!ids.length) return;
    ids.forEach((id) => readIds.current.add(id));
    read.mutate({ ids });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [inbox.data, chat.status, agent, focused]);
}

/** One stay in a chat: `at` when it began, `seen` the read point its unread messages were found past, `id` the first of them. */
interface Visit {
  agent: string;
  count: number;
  at: number;
  looked: boolean;
  seen: number;
  id: number | null;
  /** The line shown: the last visit's until this one finds its own. */
  shown: number | null;
  /** The newest message heard so far that was unread when the visit of `shown` began. */
  last: number;
}
const visitOf = (agent: string, count: number, from?: Visit): Visit => ({
  agent,
  count,
  at: Date.now(),
  looked: false,
  seen: 0,
  id: null,
  shown: from?.shown ?? null,
  last: from?.last ?? 0,
});

/** The most messages read back for the start of what is unread; past it the line stands at the oldest one read. */
const FAR_BACK = 400;

type Read = Pick<Chat, 'status' | 'messages' | 'hasOlder' | 'reading' | 'olderFailed' | 'loadOlder' | 'from'>;

/** `start`: the agent's first message the person has not had in view, found once per visit (`count` tells apart those of a chat that stays
 * open); null when all was read. A chat can open on kept lines while the app catches up, so what was sent before the visit and is heard only
 * now is unread too, and `last` grows with it; what is sent during the visit is not. */
export function useUnreadStart(agent: string, chat: Read, count = 0): { start: number | null; last: number } {
  const seen = useAgents().data?.agents.find((a) => a.key === agent)?.founder_seen;
  const { open } = useServes('chat.page');
  const [kept, setVisit] = useState(() => visitOf(agent, count));
  let visit = kept;
  if (visit.agent !== agent || visit.count !== count) visit = visitOf(agent, count, visit.agent === agent ? visit : undefined);
  const past = (after: number) => chat.messages.filter((m) => m.from === agent && m.id > after);
  if (chat.status === 'ready' && seen !== undefined && visit.id === null && (open || !visit.looked)) {
    const { looked, at } = visit;
    const ids = past(seen)
      .filter((m) => !looked || Date.parse(m.at) <= at)
      .map((m) => m.id);
    if (ids.length || !looked) visit = { ...visit, looked: true, seen, id: ids.length ? Math.min(...ids) : null };
  }
  const oldest = chat.messages.reduce((n, m) => (m.id > 0 ? Math.min(n, m.id) : n), Infinity);
  const back = visit.id !== null && visit.id !== visit.shown && visit.seen > 0 && oldest > visit.seen;
  const more = back && chat.hasOlder && !chat.olderFailed && chat.messages.length < FAR_BACK;
  if (visit.id !== null && visit.id !== visit.shown && !more) {
    const { at } = visit;
    const before = past(visit.seen).filter((m) => Date.parse(m.at) <= at);
    const id = Math.min(visit.id, ...before.map((m) => m.id));
    visit = { ...visit, id, shown: id };
  }
  if (visit.id !== null && visit.id === visit.shown) {
    const { at, last } = visit;
    const newest = Math.max(last, ...past(visit.seen).flatMap((m) => (Date.parse(m.at) <= at ? [m.id] : [])));
    if (newest > last) visit = { ...visit, last: newest };
  }
  if (visit !== kept) setVisit(visit);
  const { reading, loadOlder, from } = chat;
  useEffect(() => {
    if (more && !reading) loadOlder();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [more, reading, from]);
  return { start: visit.shown, last: visit.last };
}
