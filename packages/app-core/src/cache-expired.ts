// The "cache expired" line before the daemon has written it: an agent whose prompt cache has lapsed starts a new conversation on the person's
// next send, and the line for it belongs above that message. The daemon dates its own row just before the message; until it arrives this
// stands in, at the same place, so nothing moves when it does.
import type { ChatMessage, TranscriptItem } from '@handline/client';

const BEFORE_MS = 1000;
const isCacheExpired = (i: TranscriptItem) => i.kind === 'session' && i.session?.cause === 'cache_expired';

/** The transcript with the line a send into a lapsed cache will start, placed above that message while the daemon's own row is not in yet.
 * It is drawn for the person's first message after the agent's last line that has not failed, and never beside the daemon's row for it. */
export function withCacheExpiredLine(
  items: readonly TranscriptItem[],
  { messages, expired, agent, me }: { messages: readonly ChatMessage[]; expired: boolean; agent: string; me: string },
): readonly TranscriptItem[] {
  if (!expired) return items;
  const others = items.filter((i) => !isCacheExpired(i));
  const last = others.reduce<TranscriptItem | null>((a, i) => (!a || i.at > a.at ? i : a), null);
  const since = last?.at ?? '';
  const first = messages
    .filter((m) => m.from === me && m.to === agent && m.state !== 'failed' && m.at > since)
    .reduce<ChatMessage | null>((a, m) => (!a || m.at < a.at ? m : a), null);
  if (!first || items.some((i) => isCacheExpired(i) && i.at >= since)) return items;
  const time = Math.max(Date.parse(first.at) - BEFORE_MS, Date.parse(since) || 0);
  if (Number.isNaN(time)) return items;
  const at = new Date(time).toISOString();
  const line: TranscriptItem = {
    id: -first.id,
    at,
    kind: 'session',
    ...(last?.part !== undefined ? { part: last.part } : {}),
    session: { id: `cache-expired-${first.id}`, started: at, handoff: null, cause: 'cache_expired' },
  };
  return [...items, line];
}
