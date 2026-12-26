// The fake daemon's requests: what the founder's unseen results count and task.request, which turns a message of theirs into one. A
// test or a seed puts one in with `add`.
import type { PullAsk } from '@handline/contract';
import { Failure } from '#src/errors.ts';

interface Host {
  emit(topic: 'for_you', type: 'for_you.changed', f: { data: Record<string, unknown> }): void;
  /** The chat, for a request named by the number of a message of the founder's. */
  chat: {
    find(id: unknown): { id: number; to: string; body: string; agent: string };
    change(m: never, patch: { request_task?: number | null }): void;
  };
}
type Accepted = (said: string, extra?: object) => unknown;

/** A request: its task, the message it was made from, and, once it ended, whether the founder has seen the result. */
export type FakeRequest = { task: number; ref: string | null; seen?: boolean };

const METHODS = /^task\.request$/;

export class FakeRequests {
  readonly rows: FakeRequest[] = [];
  /** The pull request a task's Ready asks about, by task: RequestsViewRow.pull. */
  readonly pulls = new Map<number, PullAsk>();
  private host: Host;
  private next = 9000;

  constructor(host: Host) {
    this.host = host;
  }

  owns = (name: string): boolean => METHODS.test(name);
  lists = (name: string): boolean => name !== 'request.withdraw'; // an agent's (hl) call

  add(row: Partial<FakeRequest> = {}): FakeRequest {
    const full: FakeRequest = { task: row.task ?? this.next++, ref: null, ...row };
    this.rows.unshift(full);
    this.host.emit('for_you', 'for_you.changed', { data: {} }); // the unseen count may move
    return full;
  }

  call(_method: string, p: Record<string, unknown>, accepted: Accepted): unknown {
    const m = this.message(p.request);
    if (!m) throw new Failure('not_found', `no message ${String(p.request)} of the founder's`, { field: 'request' });
    const ref = `msg:${m.id}`;
    const made = this.rows.find((r) => r.ref === ref);
    if (made) return accepted('Already a request.', { task: made.task, existing: true });
    const row = this.add({ ref });
    this.host.chat.change(m as never, { request_task: row.task });
    return accepted('Request made.', { task: row.task });
  }

  /** The ended requests the founder has not seen: requests.view's new decided rows. */
  unseen = (): FakeRequest[] => this.rows.filter((r) => r.seen === false);

  /** task.seen: the result of an ended task is seen. */
  markSeen(task: number): void {
    const row = this.rows.find((r) => r.task === task && r.seen === false);
    if (!row) return;
    row.seen = true;
    this.host.emit('for_you', 'for_you.changed', { data: {} });
  }

  /** The founder's chat message a request names by its number. */
  private message(name: unknown): { id: number; to: string; body: string } | undefined {
    if (typeof name !== 'number' && !/^\d+$/.test(String(name))) return undefined;
    try {
      return this.host.chat.find(Number(name));
    } catch {
      return undefined;
    }
  }
}
