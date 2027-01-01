// The fake daemon's requests: what the founder's unseen results count and task.request, which turns a message of theirs into one. A
// test or a seed puts one in with `add`.
import type { PullAsk } from '@handline/contract';
import { Failure } from '#src/errors.ts';
import { OWNER } from '#src/names.ts';

interface Host {
  emit(topic: 'for_you', type: 'for_you.changed', f: { data: Record<string, unknown> }): void;
  /** The chat, for a request named by the number of a message of the founder's. */
  chat: {
    find(id: unknown): { id: number; to: string; body: string; agent: string };
    change(m: never, patch: { request_task?: number | null }): void;
  };
  tasks: { all(): readonly { id: number; request?: number | null; state: string; done?: string | null; created: string }[] };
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
  private readonly seenBy = new Map<string, Map<number, string>>();

  constructor(host: Host) {
    this.host = host;
  }

  owns = (name: string): boolean => METHODS.test(name);
  lists = (name: string): boolean => name !== 'request.withdraw'; // an agent's (hl) call

  add(row: Partial<FakeRequest> = {}): FakeRequest {
    const full: FakeRequest = { task: row.task ?? this.next++, ref: null, ...row };
    this.rows.unshift(full);
    if (full.seen) this.remember(full.task, OWNER);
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
  unseen = (person = OWNER): FakeRequest[] => this.rows.filter((r) => r.seen !== undefined && !this.isSeen(r.task, person));

  seenTasks(person = OWNER): Set<number> {
    return new Set([...(this.seenBy.get(person)?.keys() ?? [])].filter((task) => this.isSeen(task, person)));
  }

  /** task.seen: the result of an ended task is seen. */
  markSeen(task: number, person = OWNER): void {
    this.markAllSeen([task], person);
  }

  markAllSeen(tasks: number[], person = OWNER): void {
    if (!tasks.length) return;
    for (const task of tasks) this.remember(task, person);
    this.host.emit('for_you', 'for_you.changed', { data: {} });
  }

  private endedAt(task: number): string {
    const all = this.host.tasks.all();
    const root = all.find((row) => row.id === task);
    if (!root || (root.state !== 'done' && root.state !== 'discarded')) return '';
    return all
      .filter((row) => (row.id === task || row.request === task) && (row.state === 'done' || row.state === 'discarded'))
      .reduce((at, row) => ((row.done ?? row.created) > at ? (row.done ?? row.created) : at), '');
  }

  private remember(task: number, person: string): void {
    const at = this.endedAt(task);
    if (!at) return;
    const seen = this.seenBy.get(person) ?? new Map<number, string>();
    seen.set(task, at);
    this.seenBy.set(person, seen);
  }

  private isSeen(task: number, person: string): boolean {
    const at = this.endedAt(task);
    const seen = this.seenBy.get(person)?.get(task);
    return !!at && !!seen && at <= seen;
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
