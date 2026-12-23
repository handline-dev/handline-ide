// What opening an agent's chat marks as read, for the PC chat and the phone's: the agent's newest message (chat.seen) and what it sent
// to the Inbox about itself.
import { useEffect, useRef, useState } from 'react';
import type { Chat } from '#src/chat.ts';
import { useAgents, useInbox } from '#src/read.ts';
import { useWrite } from '#src/write.ts';
import { setReading } from '#src/reading.ts';

/** Marks the agent's newest drawn message read while the chat has the keys (`focused`); a chat on screen without them marks nothing. */
export function useChatReadMarks(agent: string, chat: Pick<Chat, 'status' | 'messages'>, { focused = true } = {}): void {
  const mark = useWrite('chat.seen', agent);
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
  const read = useWrite('inbox.mark_read');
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

/** The number of the agent's first message the person has not had in view, fixed when the chat first shows with the daemon's read
 * point (`founder_seen`): opening the chat moves that point, but the line stays where it was while the chat is open. Null when
 * everything was read, or the daemon does not serve the point. */
export function useUnreadStart(agent: string, chat: Pick<Chat, 'status' | 'messages'>): number | null {
  const seen = useAgents().data?.agents.find((a) => a.key === agent)?.founder_seen;
  const [start, setStart] = useState<{ agent: string; id: number | null } | null>(null);
  if (chat.status === 'ready' && seen !== undefined && start?.agent !== agent) {
    const ids = chat.messages.filter((m) => m.from === agent && m.id > seen).map((m) => m.id);
    setStart({ agent, id: ids.length ? Math.min(...ids) : null });
  }
  return start?.agent === agent ? start.id : null;
}
