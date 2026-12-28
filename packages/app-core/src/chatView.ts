// What a chat draws: its messages and the agent's transcript, read together in whole parts, so both reach back to the same time.
import type { ChatMessage, Proposal, TranscriptItem } from '@handline/client';
import { timeline, type TimelineEntry } from '#src/chat.ts';
import { withCacheExpiredLine } from '#src/cache-expired.ts';

export interface ChatSource {
  messages: readonly ChatMessage[];
  items: readonly TranscriptItem[];
  /** When the oldest part read begins; null when the chat was read to its start. */
  from: string | null;
  /** The chat has parts older than those read. */
  older: boolean;
}

/** The entries to draw, oldest first, and whether older ones are still to be read above them. Nothing older than `from` is drawn: a
 * run request asked before it, or a line a late event told of that no page read holds. */
export function chatView(
  s: ChatSource,
  agent: string,
  {
    asked = [],
    steps = false,
    cacheExpired = false,
    me = '',
  }: { asked?: readonly Proposal[]; steps?: boolean; cacheExpired?: boolean; me?: string } = {},
): { entries: TimelineEntry[]; older: boolean } {
  const drawn = (at: string) => s.from === null || at >= s.from;
  const entries = timeline({
    messages: s.messages.filter((m) => drawn(m.at)),
    items: withCacheExpiredLine(s.items, { messages: s.messages, expired: cacheExpired, agent, me }).filter((i) => drawn(i.at)),
    agent,
    asked: asked.filter((p) => drawn(p.created)),
    steps,
  });
  return { entries, older: s.older };
}
