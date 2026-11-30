// An answered run request is a step of the turn it was asked in, as a coding agent's terminal keeps an approved command among its
// tool calls: folded into the turn's record and counted there, not drawn as a message of its own.
import type { TranscriptItem } from '@handline/client';
import type { TimelineEntry } from '#src/chat.ts';
import { runCommand, runOutcome } from '#src/command.ts';

/** How the request ended, on the step: `ran` when its command ran (well or not), `word` the outcome as the step says it. */
export type Asked = { ran: boolean; word: string };
export const askedOf = (i: TranscriptItem): Asked | undefined => (i as TranscriptItem & { asked?: Asked }).asked;

/** A request that is answered and no longer running becomes a Bash step; one still open or running stays a request. */
export function askAsStep(e: TimelineEntry): TimelineEntry {
  if (e.kind !== 'proposal') return e;
  const end = runOutcome(e.proposal);
  if (!end || end.mark === 'running') return e;
  const ran = end.mark === 'ok' || end.mark === 'fail';
  const word = end.mark === 'ok' ? 'you allowed' : end.word.toLowerCase();
  const item: TranscriptItem & { asked: Asked } = {
    id: -e.id,
    at: e.at,
    kind: 'tool',
    tool: 'Bash',
    text: runCommand(e.proposal),
    asked: { ran, word },
  };
  return { kind: 'item', at: e.at, id: item.id, item };
}
