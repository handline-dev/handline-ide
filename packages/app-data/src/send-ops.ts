// The operation id of a message belongs to the message, not its text: each send makes one, and a retry of a failed row sends the
// row's own, which a refusal made anew (chat-writes). Two messages with the same text are two operations.
import type { ChatMessage, Receipt } from '@handline/client';
import type { DraftKey } from '#src/kept-files.ts';

export const newOperationId = () => `op-${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`;

export type Delivery = 'now' | 'queue';

/** A message that opens a task for the agent: the message is its brief. */
export type SendTask = { title: string };

/** A send's operation: a retry repeats its params, delivery included; `message` is the row it shows, failed once it did not go. */
export interface Operation {
  daemon: string;
  op: string;
  message: ChatMessage;
  delivery?: Delivery;
  task?: SendTask;
  attachmentDrafts?: DraftKey[];
}
const draftTransfers = new Map<string, DraftKey[]>();
export function transferDrafts(op: string, drafts: DraftKey[]) {
  if (drafts.length) draftTransfers.set(op, drafts);
}
export function takeDraftTransfer(op: string) {
  const drafts = draftTransfers.get(op);
  draftTransfers.delete(op);
  return drafts;
}
/** The operation of each row a send put in the cache, by the row's provisional id. */
const ops = new Map<number, Operation>();
export const discardingRows = new Set<number>();
const heard = new Set<(o: Operation, now: 'kept' | 'gone') => void>();
/** Hears each operation as it is remembered or changed, and once more when it is gone; returns the way to stop. */
export function onOperation(f: (o: Operation, now: 'kept' | 'gone') => void): () => void {
  heard.add(f);
  return () => void heard.delete(f);
}
/** A retry's row takes the operation over from the row that failed. */
export function rememberOperation(o: Operation): void {
  for (const [row, x] of ops) if (x.op === o.op) ops.delete(row);
  ops.set(o.message.id, o);
  for (const f of heard) f(o, 'kept');
}
/** The messages to an agent that did not go and were neither sent again nor discarded: the daemon has none of them, so a read adds them. */
export const failedTo = (daemon: string, agent: string): ChatMessage[] =>
  [...ops.values()]
    .filter((o) => o.daemon === daemon && o.message.to === agent && o.message.state === 'failed' && !discardingRows.has(o.message.id))
    .map((o) => o.message);
export const operationOf = (row: number) => ops.get(row);
export const forgetOperation = (op: string) => {
  for (const [row, x] of ops) if (x.op === op) forgetRow(row);
};
export function forgetRow(row: number): void {
  const o = ops.get(row);
  if (!o) return;
  ops.delete(row);
  for (const f of heard) f(o, 'gone');
}

const RANK: Record<Receipt['state'], number> = { queued: 0, sent: 1, confirmed: 2, unknown: 2 };

/** The receipt to keep: a stale reply never takes a message back from where an event already put it. Unknown words count as sent. */
export function laterReceipt(have: Receipt | undefined, got: Receipt | undefined): Receipt | undefined {
  if (!have || !got) return got ?? have;
  const r = (x: Receipt) => RANK[x.state] ?? 1;
  return r(got) > r(have) ? got : have;
}
