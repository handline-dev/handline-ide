// An answered run request is a step of the turn it was asked in, as a coding agent's terminal keeps an approved command among its
// tool calls: folded into the turn's record and counted there, not drawn as a message of its own. Until the agent says something after
// it ended, it stays its own card, so the person who answered it sees how it ended.
import type { TranscriptItem } from '@handline/client';
import type { TimelineEntry } from '#src/chat.ts';
import { runCommand, runOutcome } from '#src/command.ts';

/** How the request ended, on the step: `ran` when its command ran (well or not), `word` the outcome as the step says it, `output` the
 *  last rows of its run. */
export type Asked = { ran: boolean; word: string; output?: string };
export const askedOf = (i: TranscriptItem): Asked | undefined => (i as TranscriptItem & { asked?: Asked }).asked;

const endOf = (e: Extract<TimelineEntry, { kind: 'proposal' }>) => e.proposal.run?.ended ?? e.proposal.settled ?? e.at;

const AGENTS = new Set(['tool', 'reply', 'thinking']);
const agentsLine = (e: TimelineEntry, agent: string) =>
  (e.kind === 'item' && AGENTS.has(e.item.kind)) || (e.kind === 'message' && e.message.from === agent);

/** When `agent` last said or did something in these entries, in ms; -Infinity for never. */
export function lastLineOf(entries: TimelineEntry[], agent: string): number {
  let last = -Infinity;
  for (const e of entries) if (agentsLine(e, agent)) last = Math.max(last, Date.parse(e.at));
  return last;
}

/** Each answered request that is no longer running and has a line of `agent`'s after its end becomes a Bash step; the rest stay requests. */
export function asksAsSteps(entries: TimelineEntry[], agent: string): TimelineEntry[] {
  const last = lastLineOf(entries, agent);
  return entries.map((e) => (e.kind === 'proposal' && last > Date.parse(endOf(e)) ? askAsStep(e) : e));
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
    asked: { ran, word, output: e.proposal.run?.output },
  };
  return { kind: 'item', at: e.at, id: item.id, item };
}
