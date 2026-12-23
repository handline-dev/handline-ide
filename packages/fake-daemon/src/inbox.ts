// The fake daemon's inbox: results, decisions, blocks and prompts for the founder, newest first, on the inbox topic.
import type { InboxItem, Prompt, Timestamp } from '@handline/contract';
import { Later } from '#src/conn.ts';
import { Failure, invalidParams, refused } from '#src/errors.ts';
import { seedInbox } from '#src/fixtures.ts';

/** The item kinds Requests answers from. */
const PENDING = new Set(['ask', 'decision', 'prompt']);

/** What the inbox needs of the daemon that hosts it: to emit on its topic, and on for_you when Requests may move. */
interface Host {
  emit(topic: 'inbox' | 'for_you', type: string, f: { agent?: string; title?: string; data: Record<string, unknown> }): void;
  /** The tasks, where the founder's reply to an ask a comment raised goes: a comment on that task, a reply to the comment. */
  tasks: { comment(p: Record<string, unknown>, op: 'add', person: string): number };
}

export class FakeInbox {
  private items: InboxItem[] = [];
  private nextId = 1;
  private host: Host;
  private now: () => Timestamp;
  private on: boolean;

  /** `on` false is a daemon that does not serve the inbox: it lists none of its methods and holds no items. */
  constructor(host: Host, now: () => Timestamp, on: boolean) {
    this.host = host;
    this.now = now;
    this.on = on;
    if (on) seedInbox(this, now());
  }

  /** Whether the daemon lists this method. */
  lists = (name: string): boolean => name !== 'inbox.queue' && (this.on || !name.startsWith('inbox.')); // inbox.queue is an agent's (hl) call

  private emit(type: 'inbox.added' | 'inbox.changed', item: InboxItem) {
    this.host.emit('inbox', type, { agent: item.agent ?? undefined, title: item.title, data: item });
    if (PENDING.has(item.kind)) this.host.emit('for_you', 'for_you.changed', { data: {} });
  }

  /** One inbox method; `accepted` makes the reply of a write. */
  call({ method, p, accepted }: { method: string; p: Record<string, unknown>; accepted: (said: string) => unknown }): unknown {
    switch (method) {
      case 'inbox.list':
        return this.listWaiting(p);
      case 'inbox.mark_read':
        this.markRead(p);
        return accepted('Marked read.');
      default:
        throw refused({ gate: 'unsupported', reason: `the fake daemon does not serve ${method}` });
    }
  }

  /** A list that finds nothing and asks to wait (wait_s) is answered after the wait, with what the list is then; the connection goes on meanwhile. */
  private listWaiting(p: Record<string, unknown>): unknown {
    const now = this.list(p);
    const wait = typeof p.wait_s === 'number' ? p.wait_s : 0;
    if (wait <= 0 || (now as { items: unknown[] }).items.length) return now;
    return new Later(
      new Promise((resolve) => {
        setTimeout(() => resolve(this.list(p)), wait * 1000).unref();
      }),
    );
  }

  /** A seed's clean start: no items. */
  clear(): void {
    this.items = [];
  }

  unread(): number {
    return this.items.filter((i) => !i.read).length;
  }

  /** Puts a new item at the top and announces it. */
  add(item: Partial<InboxItem> & { kind: string; title: string }): InboxItem {
    const full: InboxItem = {
      id: this.nextId++,
      agent: null,
      body: '',
      evidence: null,
      task: null,
      created: this.now(),
      read: false,
      prompt: null,
      ...item,
    };
    this.items.unshift(full);
    this.emit('inbox.added', { ...full });
    return full;
  }

  list(p: Record<string, unknown>): { items: InboxItem[]; more: boolean } {
    if (p.limit !== undefined && !(Number.isInteger(p.limit) && Number(p.limit) >= 1))
      throw invalidParams('limit is a whole number of at least 1', 'limit');
    if (p.wait_s !== undefined && !(typeof p.wait_s === 'number' && p.wait_s >= 0 && p.wait_s <= 600))
      throw invalidParams('wait_s is from 0 to 600 seconds', 'wait_s');
    const limit = typeof p.limit === 'number' ? p.limit : 50;
    const rows = this.items.filter((i) => {
      const kind = (typeof p.kind !== 'string' || i.kind === p.kind) && (typeof p.agent !== 'string' || i.agent === p.agent);
      return (p.unread !== true || !i.read) && kind && (typeof p.before !== 'number' || i.id < p.before);
    });
    return { items: rows.slice(0, limit).map((i) => ({ ...i })), more: rows.length > limit };
  }

  markRead(p: Record<string, unknown>): void {
    const ids = Array.isArray(p.ids) ? p.ids : [];
    for (const id of ids) this.change(this.find(id), { read: true });
  }

  /** The open ask that comment `comment` on `task` raised. */
  askOf(task: number, comment: number): InboxItem | undefined {
    return this.items.find((i) => i.task === task && i.comment === comment && !i.read);
  }

  /** Changes an item's text, as an edit of the comment it came from does. */
  retext(item: InboxItem, text: string): void {
    this.change(item, { title: text, body: text });
  }

  /** Closes the open asks that comments raised: of one task, or of every task (`task` undefined). */
  closeAsks(task?: number): void {
    for (const i of this.items)
      if (i.comment !== undefined && !i.read && (task === undefined || i.task === task)) this.change(i, { read: true });
  }

  /** The open prompts its items carry. */
  get prompts(): Prompt[] {
    return this.items.flatMap((i) => (i.prompt && !i.read ? i.prompt : []));
  }

  /** Closes the item that carries prompt `id`, once it is answered, and tells that its Requests row is gone. */
  closePrompt(id: string): void {
    for (const i of this.items) if (i.prompt?.id === id && !i.read) this.change(i, { read: true });
    this.host.emit('for_you', 'for_you.closed', { data: { kind: 'prompt', id } });
  }

  /** Closes one ask. */
  close(item: InboxItem): void {
    this.change(item, { read: true });
  }

  private find(id: unknown): InboxItem {
    const item = this.items.find((i) => i.id === id);
    if (!item) throw new Failure('not_found', `no inbox item ${String(id)}`);
    return item;
  }
  private change(item: InboxItem, patch: Partial<InboxItem>) {
    Object.assign(item, patch);
    this.emit('inbox.changed', { ...item });
  }
}
