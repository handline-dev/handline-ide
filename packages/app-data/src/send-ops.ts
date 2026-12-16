// The operation id of a message belongs to the message, not its text: each send makes one, and a retry of a failed row sends the
// row's own, which a refusal made anew (chat-writes). Two messages with the same text are two operations.
import type { ChatMessage, Receipt } from '@handline/client';

export const newOperationId = () => `op-${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`;

export type Delivery = 'now' | 'queue';

/** A message that opens a task for the agent: the message is its brief. */
export type SendTask = { title: string };

/** A send's operation: a retry repeats its params, delivery included; `message` is the row it shows, failed once it did not go. */
interface Operation {
  daemon: string;
  op: string;
  message: ChatMessage;
  delivery?: Delivery;
  task?: SendTask;
}
/** The operation of each row a send put in the cache, by the row's provisional id. */
const ops = new Map<number, Operation>();
export const rememberOperation = (o: Operation) => void ops.set(o.message.id, o);
/** The messages to an agent that did not go and were neither sent again nor discarded: the daemon has none of them, so a read adds them. */
export const failedTo = (daemon: string, agent: string): ChatMessage[] =>
  [...ops.values()].filter((o) => o.daemon === daemon && o.message.to === agent && o.message.state === 'failed').map((o) => o.message);
export const operationOf = (row: number) => ops.get(row);
export const forgetOperation = (op: string) => {
  for (const [row, x] of ops) if (x.op === op) ops.delete(row);
};
export const forgetRow = (row: number) => void ops.delete(row);

const RANK: Record<Receipt['state'], number> = { queued: 0, sent: 1, confirmed: 2, unknown: 2 };

/** The receipt to keep: a stale reply never takes a message back from where an event already put it. Unknown words count as sent. */
export function laterReceipt(have: Receipt | undefined, got: Receipt | undefined): Receipt | undefined {
  if (!have || !got) return got ?? have;
  const r = (x: Receipt) => RANK[x.state] ?? 1;
  return r(got) > r(have) ? got : have;
}
