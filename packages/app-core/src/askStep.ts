// An answered run request is a step of the turn it was asked in, as a coding agent's terminal keeps an approved command among its
// tool calls: folded into the turn's record and counted there, not drawn as a message of its own. Until the person writes in the chat
// after it ended, it stays its own card, so they see how it ended: the agent's own next line comes within seconds, told by the daemon.
import type { TranscriptItem } from '@handline/client';
import type { TimelineEntry } from '#src/chat.ts';
import { runCommand, runOutcome } from '#src/command.ts';

/** How the request ended, on the step: `ran` when its command ran (well or not), `word` the outcome as the step says it, `output` the
 *  last rows of its run, `title` its exit code, for the hover. */
export type Asked = { ran: boolean; word: string; output?: string; title?: string };
export const askedOf = (i: TranscriptItem): Asked | undefined => (i as TranscriptItem & { asked?: Asked }).asked;

const endOf = (e: Extract<TimelineEntry, { kind: 'proposal' }>) => e.proposal.run?.ended ?? e.proposal.settled ?? e.at;

/** When `me`, the person, last wrote in these entries, in ms; -Infinity for never. */
export function lastSaidBy(entries: TimelineEntry[], me: string): number {
  let last = -Infinity;
  for (const e of entries) if (e.kind === 'message' && e.message.from === me) last = Math.max(last, Date.parse(e.at));
  return last;
}

/** Each answered request that is no longer running and has a message of `me`'s after its end becomes a Bash step; the rest stay
 *  requests. A run that failed stays its own line, never folded: its failure is the person's to see. */
export function asksAsSteps(entries: TimelineEntry[], me: string): TimelineEntry[] {
  const last = lastSaidBy(entries, me);
  return entries.map((e) =>
    e.kind === 'proposal' && last > Date.parse(endOf(e)) && runOutcome(e.proposal)?.mark !== 'fail' ? askAsStep(e) : e,
  );
}

function askAsStep(e: Extract<TimelineEntry, { kind: 'proposal' }>): TimelineEntry {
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
    asked: { ran, word, output: e.proposal.run?.output, title: end.title },
  };
  return { kind: 'item', at: e.at, id: item.id, item };
}
