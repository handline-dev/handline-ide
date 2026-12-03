// What a chat draws. The messages and the agent's transcript are paged separately, so a page of one can reach back further than the other's;
// only the stretch both have read is drawn, otherwise the head of the chat would show one kind of line alone.
import type { ChatMessage, Proposal, TranscriptItem } from '@handline/client';
import { timeline, type TimelineEntry } from '#src/chat.ts';

export interface ChatSource {
  messages: readonly ChatMessage[];
  items: readonly TranscriptItem[];
  /** The daemon has older lines of this kind than the oldest read. */
  moreMessages: boolean;
  moreItems: boolean;
}

/** The time before which a source has not been read: its oldest line, when it has older ones; null when it was read to the start. */
const readFrom = (lines: readonly { at: string }[], more: boolean): string | null =>
  more && lines.length ? lines.reduce((a, l) => (l.at < a ? l.at : a), lines[0].at) : null;

/** The coverage watermark: the oldest time both sources have read, or null when both reached the start of the chat. */
export function coverage(s: ChatSource): string | null {
  const [a, b] = [readFrom(s.messages, s.moreMessages), readFrom(s.items, s.moreItems)];
  if (a === null || b === null) return a ?? b;
  return a > b ? a : b;
}

/** The entries to draw, oldest first, and whether older ones are still to be read above them. */
export function chatView(
  s: ChatSource,
  agent: string,
  { asked = [], steps = false }: { asked?: readonly Proposal[]; steps?: boolean } = {},
): { entries: TimelineEntry[]; floor: string | null; older: boolean } {
  const floor = coverage(s);
  const drawn = (at: string) => floor === null || at >= floor;
  const entries = timeline({
    messages: s.messages.filter((m) => drawn(m.at)),
    items: s.items.filter((i) => drawn(i.at)),
    agent,
    asked: asked.filter((p) => drawn(p.created)),
    steps,
  });
  return { entries, floor, older: s.moreMessages || s.moreItems };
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
  if (top < 0 || !isRecord(rows[top]!)) return { rows, held: false };
  return { rows: rows.slice(top + 1), held: true };
}
