// What a chat draws: its messages and the agent's transcript, read together in whole parts, so both reach back to the same time.
import type { ChatMessage, Proposal, TranscriptItem } from '@handline/client';
import { timeline, type TimelineEntry } from '#src/chat.ts';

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
  { asked = [], steps = false }: { asked?: readonly Proposal[]; steps?: boolean } = {},
): { entries: TimelineEntry[]; older: boolean } {
  const drawn = (at: string) => s.from === null || at >= s.from;
  const entries = timeline({
    messages: s.messages.filter((m) => drawn(m.at)),
    items: s.items.filter((i) => drawn(i.at)),
    agent,
    asked: asked.filter((p) => drawn(p.created)),
    steps,
  });
  return { entries, older: s.older };
}

/** While older lines remain, the topmost record may be cut by the page edge, so its count would climb as pages land: it is held back
 *  (`held`) until a line above it is read that a run never joins across (`bound`: a person's message, a turn's end). Lines that
 *  draw nothing, and lines a run takes in (a task card, a restart), do not count as above. */
export function holdTopRecord<R>(
  rows: R[],
  { older, isRecord, bound }: { older: boolean; isRecord: (r: R) => boolean; bound: (r: R) => boolean },
): { rows: R[]; held: boolean } {
  if (!older) return { rows, held: false };
  const top = rows.findIndex((r) => isRecord(r) || bound(r));
  if (top < 0 || !isRecord(rows[top])) return { rows, held: false };
  return { rows: rows.slice(top + 1), held: true };
}
