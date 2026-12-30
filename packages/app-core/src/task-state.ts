// The state a task shows, the same on both apps: the key picks the mark and colour, the word is what the screen says.
import { isPersonKey } from '#src/chat.ts';
import { taskOutcome } from '#src/task-outcome.ts';

export const STATE_WORD: Record<string, string> = {
  draft: 'Draft',
  queued: 'Up next',
  pending: 'Pending',
  doing: 'Doing',
  waiting: 'Your turn',
  later: 'Later',
  blocked: 'Waiting on',
  done: 'Done',
  discarded: 'Discarded',
  failed: 'Failed',
  stopped: 'Stopped',
  paused: 'Paused',
};

/** "Failed: <the checker's one line>" for a done task whose evidence says FAIL, else null. */
export const failedLine = (evidence: string | null | undefined, title?: string | null): string | null => {
  const o = taskOutcome(evidence, title);
  if (o.verdict !== 'FAIL') return null;
  const line = o.rest.split('\n')[0].trim();
  return line ? `Failed: ${line}` : 'Failed';
};

export type Lookable = {
  state: string;
  waiting?: { on: string } | null;
  turns?: unknown[] | null;
  acting?: string | null;
  block_reason: string | null;
  hold_reason: string | null;
  evidence?: string | null;
  title?: string;
};

/** The state key of a task: a draft is a Draft whatever turn it carries; the hand only when the viewer is needed (their turn on top;
 *  any person's when no viewer is given); another person's turn reads as Waiting on, other waits as queued or blocked. */
export const stateKey = (t: Lookable, viewer?: string | null): string => {
  const open = !['done', 'discarded'].includes(t.state);
  const persons = !!t.turns?.length && isPersonKey(t.acting);
  const others = persons && !!viewer && t.acting !== viewer;
  const later = open && t.waiting?.on === 'later';
  const onFounder = open && !others && !later && (t.waiting?.on === 'founder' || persons);
  const blocked = open && (others || (t.state !== 'queued' && !!(t.waiting || t.block_reason)));
  const failed = t.state === 'done' && failedLine(t.evidence, t.title) !== null;
  return t.state === 'draft' ? 'draft' : later ? 'later' : onFounder ? 'waiting' : blocked ? 'blocked' : failed ? 'failed' : t.state;
};
