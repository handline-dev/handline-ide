// The fake daemon's chat messages and transcripts: what chat.page, chat.transcript and the finders answer, and the one place a message changes.
import type {
  Attachment,
  ChatLine,
  ChatLineRemoved,
  ChatMessage,
  ImagePart,
  Task,
  TextPart,
  TranscriptItem,
  Working,
} from '@handline/contract';
import { refs } from '#src/attachments.ts';
import { aroundOf, pageOf, partsOf, tasksNamed } from '#src/chat-page.ts';
import { searchHits } from '#src/chat-search.ts';
import { lean, whole } from '#src/lean.ts';
import { Failure } from '#src/errors.ts';
import { FOUNDER } from '#src/founder.ts';
import { OWNER, PEOPLE } from '#src/names.ts';
import { hiredFrom } from '#src/tempview.ts';

const isPerson = (k: string) => k === FOUNDER || PEOPLE.some((p) => p.key === k);

const PARENT_WORDS = 300;

/** The person whose own chat with an agent the message is part of, as the daemon's chatPerson; '' for any other message. */
function chatPerson(m: ChatMessage): string {
  // The owner goes by two keys here, and a person an owner invited by theirs (FakePeople), p2 on.
  const person = (k: string) => (isPerson(k) ? OWNER : /^p\d+$/.test(k) ? k : '');
  const [from, to] = [person(m.from), person(m.to)];
  return (m.kind === 'message' || m.kind === 'say') && !from !== !to ? from || to : '';
}

export type Emit = (
  type: 'chat.working' | 'chat.line' | 'chat.line_removed',
  agent: string,
  data: Working | ChatLine | ChatLineRemoved,
) => void;

/** The rows of tasks by number, as tasks.list gives them. */
export type TaskRows = (ids: number[]) => Task[];

export class ChatFailure extends Error {
  code: 'not_found' | 'refused' | 'bad_request';
  gate?: string;
  constructor(code: 'not_found' | 'refused' | 'bad_request', message: string, gate?: string) {
    super(message);
    this.code = code;
    this.gate = gate;
  }
}

export interface Thread {
  items: TranscriptItem[];
  working: Working;
}
export const IDLE: Working = { turn_running: false, line: null, since: null };

interface ChatHost {
  sessions: Map<string, { structured?: boolean; state: string; unprompted?: boolean }>;
  uploads: { info(id: string): Attachment | null };
}

export class ChatStore {
  protected messages: (ChatMessage & { agent: string })[] = [];
  protected threads = new Map<string, Thread>();
  protected steps: (() => void)[] = [];
  protected nextId = 100;
  /** Item ids are one run across agents, so an id of another agent's transcript is no item of this one. */
  protected nextItem = 1;

  protected emit: Emit;
  protected now: () => string;
  protected sessions: Map<string, { structured?: boolean; state: string; unprompted?: boolean }>;
  private uploads: { info(id: string): Attachment | null };

  constructor(emit: Emit, now: () => string, { sessions, uploads }: Pick<ChatHost, 'sessions' | 'uploads'>) {
    this.emit = emit;
    this.now = now;
    this.sessions = sessions;
    this.uploads = uploads;
  }

  protected thread(agent: string): Thread {
    let t = this.threads.get(agent);
    if (!t) this.threads.set(agent, (t = { items: [], working: { ...IDLE } }));
    return t;
  }
  /** A message by its number, its msg_ name or a bare hash (6 to 12 hex characters of its ref), as requestref.Resolve reads them. */
  find(id: unknown): ChatMessage & { agent: string } {
    let found = this.messages.filter((x) => x.id === id);
    if (typeof id === 'string') {
      const hash = id.trim().toLowerCase().replace(/^msg_/, '');
      if (hash.startsWith('#')) throw new ChatFailure('bad_request', `${hash} is a pull request; a message is msg_<hash>`);
      if (!/^[0-9a-f]{6,12}$/.test(hash)) throw new ChatFailure('bad_request', 'a message is msg_<hash>, or 6 to 12 hex characters of it');
      found = this.messages.filter((x) => x.ref?.startsWith(hash));
      if (found.length > 1) throw new ChatFailure('bad_request', `msg_${hash} is ambiguous: give more of the hash`);
    }
    if (!found.length) throw new ChatFailure('not_found', `no message ${String(id)}`);
    return found[0];
  }
  /** The message whose run in that window has not ended. */
  running(terminal: string): (ChatMessage & { agent: string }) | undefined {
    return this.messages.find((m) => m.runs?.some((r) => r.terminal === terminal && r.state === 'running'));
  }
  /** Agent's reply item with that id, as shell.open's "r<id>:<n>" names it. */
  agentReply(agent: string, id: number): TranscriptItem | undefined {
    return this.thread(agent).items.find((i) => i.id === id && i.kind === 'reply');
  }
  /** The reply item whose run in that window has not ended, with its agent. */
  runningItem(terminal: string): { agent: string; item: TranscriptItem } | undefined {
    for (const [agent, t] of this.threads) {
      const item = t.items.find((i) => i.runs?.some((r) => r.terminal === terminal && r.state === 'running'));
      if (item) return { agent, item };
    }
    return undefined;
  }
  /** Changes a transcript item and tells it again. */
  changeItem(agent: string, item: TranscriptItem, patch: Partial<TranscriptItem>) {
    Object.assign(item, patch);
    this.tellItem(agent, item);
  }
  change(m: ChatMessage & { agent: string }, patch: Partial<ChatMessage>) {
    const was = this.listed(m);
    Object.assign(m, patch, { state_at: this.now() });
    if (was && !this.listed(m)) this.emit('chat.line_removed', m.agent, { message: m.id });
    else this.tell(m);
  }
  /** How many messages name image id or were sent with it: attachment.remove's count. */
  naming(id: string): number {
    return this.messages.filter((m) => refs(m.body).includes(id) || m.attachments?.some((a) => a.id === id)).length;
  }
  /** Every stored part through mark, so one of an image the founder removed reads gone and removed. */
  remark(mark: (part: TextPart | ImagePart) => TextPart | ImagePart): void {
    for (const m of this.messages) if (m.parts) m.parts = m.parts.map(mark);
  }
  protected view({ agent: _agent, ...m }: ChatMessage & { agent: string }): ChatMessage {
    const words = this.parentWords(m);
    const { attachments: sent, parts: cut, ...rest } = m;
    // An image the body names is listed only while it is kept; one sent without being named stays as it was sent.
    const named = refs(m.body);
    const attachments = sent?.flatMap((a) => (named.includes(a.id) ? (this.uploads.info(a.id) ?? []) : a));
    const parts = cut?.map((x) =>
      'image' in x && !x.gone && !this.uploads.info(x.image.id) ? { image: { id: x.image.id }, caption: x.caption, gone: true } : x,
    );
    return {
      ...rest,
      tasks: [...m.tasks],
      ...(attachments?.length ? { attachments } : {}),
      ...(parts ? { parts } : {}),
      ...(words ? { parent_text: words } : {}),
    };
  }
  /** The first words of the message's parent; none of a person's chat with an agent on a message outside that chat. */
  private parentWords(m: ChatMessage): string {
    const parent = m.parent == null ? undefined : this.messages.find((x) => x.id === m.parent);
    if (!parent) return '';
    const person = chatPerson(parent);
    return person && person !== chatPerson(m) ? '' : [...parent.body].slice(0, PARENT_WORDS).join('');
  }

  /** Queues a scripted step, run by a later tick. */
  later(step: () => void): void {
    this.steps.push(step);
  }

  /** Adds a message without events: history that was there before any client connected. */
  seed(agent: string, m: Partial<ChatMessage> & { body: string; from: string; to: string }): number {
    const at = m.at ?? this.now();
    const id = this.nextId++;
    const msg = {
      id,
      ref: (Math.imul(id, 0x9e3779b1) >>> 0).toString(16).padStart(8, '0') + id.toString(16).padStart(4, '0'), // a hash's look: prefixes differ
      at,
      state_at: at,
      state: m.landing ?? 'delivered',
      landing: 'delivered',
      sending_reason: null,
      delivered_at: at,
      typed_at: at,
      landed_at: at,
      parent: null,
      kind: 'message',
      tasks: [],
      ...m,
      // `human` is how an agent names the person; the daemon keeps their key.
      from: m.from === 'human' ? OWNER : m.from,
      to: m.to === 'human' ? OWNER : m.to,
      agent,
    } as ChatMessage & { agent: string };
    msg.state = msg.landing;
    this.messages.push(msg);
    return msg.id;
  }
  seedItem(agent: string, item: Omit<TranscriptItem, 'id' | 'at'> & { at?: string }): number {
    const t = this.thread(agent);
    const at = item.at ?? this.now();
    const id = this.newItemId(item.kind, at);
    t.items.push({ id, ...item, at });
    return id;
  }
  /** An item's id as the daemon makes it (transcript.ItemID): its second, its source and its row's number, a reply's doubled. */
  protected newItemId(kind: TranscriptItem['kind'], at: string): number {
    const n = this.nextItem++;
    return Math.floor(Date.parse(at) / 1000) * 1_000_000 + (kind === 'reply' ? n * 2 : 300_000 + n);
  }
  /** A transcript item the daemon writes now, told as a line. */
  addItem(agent: string, item: Omit<TranscriptItem, 'id' | 'at'>): void {
    const id = this.seedItem(agent, item);
    this.tellItem(
      agent,
      this.thread(agent).items.find((i) => i.id === id)!,
    );
  }
  /** What the agent says to another agent or a person (an hl say), drawn in its chat. */
  say(agent: string, to: string, body: string): number {
    const id = this.seed(agent, { body, from: agent, to, at: this.now() });
    this.tell(this.find(id));
    return id;
  }
  /** A question from the agent to the person, waiting for the person. */
  ask(agent: string, body: string, person: string): number {
    const at = this.now();
    const id = this.seed(agent, {
      body,
      from: agent,
      to: person,
      at,
      kind: 'question',
    });
    this.tell(this.find(id));
    return id;
  }

  // ---- methods ----

  /** The newest `limit` of the seat's items, whichever task they were for: the fake keeps no hires. */
  transcriptOf(p: Record<string, unknown>) {
    const t = this.thread(String(p.agent));
    return { items: t.items.slice(-((p.limit as number | undefined) ?? 50)).map((i) => this.shown(i)), working: t.working };
  }

  /** One tool or thinking item of the agent whole. */
  step(p: Record<string, unknown>): TranscriptItem {
    const i = this.thread(String(p.agent)).items.find((x) => x.id === p.item && (x.kind === 'tool' || x.kind === 'thinking'));
    if (!i) throw new Failure('not_found', `<@${String(p.agent)}> has no step ${String(p.item)}`, { what: 'item', name: String(p.item) });
    return whole(i);
  }

  /** The newest message number the person has seen per agent. */
  readonly seenUpTo = new Map<string, number>();
  seen(p: Record<string, unknown>) {
    if (typeof p.agent !== 'string' || typeof p.up_to !== 'number') throw new ChatFailure('bad_request', 'agent and up_to are needed');
    this.seenUpTo.set(p.agent, Math.max(this.seenUpTo.get(p.agent) ?? 0, p.up_to));
  }
  /** chat.seen for every agent that wrote to the person, up to the newest message when it runs. */
  seenAll() {
    const newest = Math.max(0, ...this.messages.map((m) => m.id));
    for (const m of this.messages) if (m.to === OWNER && m.from !== OWNER) this.seen({ agent: m.from, up_to: newest });
  }
  private parts(agent: string) {
    const sent = this.messages.filter((m) => m.agent === agent);
    const listed = sent.filter((m) => this.listed(m)).map((m) => this.view(m));
    return partsOf({ agent, sent, listed, items: this.thread(agent).items.map((i) => this.shown(i)), isPerson });
  }
  /** The newest whole parts of the chat, or those before a page's `before`, with every line they hold and the rows of the tasks they name. */
  page(p: Record<string, unknown>, person: string, tasks: TaskRows) {
    const agent = String(p.agent);
    const got = pageOf(this.parts(agent), { cursor: p.before, limit: p.limit as number | undefined });
    const wrote = this.messages.filter((m) => m.from === person && m.to === agent && m.kind !== 'task' && m.landing !== 'withdrawn');
    return {
      ...got,
      tasks: tasks(tasksNamed(got)),
      working: this.thread(agent).working,
      wrote_at:
        wrote
          .map((m) => m.at)
          .sort()
          .at(-1) ?? null,
    };
  }
  /** The whole parts around a message, its messages newest first, in the chat that shows it. */
  locate(p: Record<string, unknown>, tasks: TaskRows) {
    const m = this.find(p.request);
    const agent = typeof p.agent === 'string' ? p.agent : m.agent;
    const { messages, items, older, newer } = aroundOf(this.parts(agent), { id: m.id, limit: p.limit as number | undefined });
    return {
      agent,
      message: messages.find((x) => x.id === m.id) ?? this.view(m),
      messages: [...messages].reverse(),
      more_older: older,
      more_newer: newer,
      transcript: items,
      tasks: tasks(tasksNamed({ messages, items })),
    };
  }
  /** Messages whose body holds the text, newest first, each with the agent whose chat lists it. */
  search(p: Record<string, unknown>) {
    const hits = searchHits(this.messages, p, (m) => this.listed(m));
    return { messages: hits.map((m) => ({ ...this.view(m), agent: m.agent })) };
  }
  /** Every message a chat draws, with the chat that shows it, for a read across chats (search). */
  drawn() {
    return this.messages.filter((m) => this.listed(m)).map((m) => ({ ...m, task: m.tasks?.[0]?.id }));
  }
  /** The daemon's rule for what an agent's chat lists, for the chat a message was seeded in: a person's words with it (not a person's
   * task delivery), what it says to another agent, a task another agent gives it, a scheduled message; never the board's, and nothing
   * between it and its own temps, either way. A message never delivered is left out, save a task the chat's agent opened. */
  protected listed(m: ChatMessage & { agent: string }): boolean {
    const carriesTask = m.kind === 'task' && !!m.tasks?.length;
    if (m.from === 'sys') return false;
    if (m.landing === 'withdrawn' && !(m.from === m.agent && carriesTask)) return false;
    if (m.from === 'schedule') return true;
    if (isPerson(m.from)) return !carriesTask;
    if (m.from === m.agent) return hiredFrom(this.sessions, m.to) !== m.agent;
    return m.to === m.agent && carriesTask && hiredFrom(this.sessions, m.from) !== m.agent;
  }
  /** A message to its chat, when the chat lists it. */
  protected tell(m: ChatMessage & { agent: string }): void {
    if (this.listed(m)) this.emit('chat.line', m.agent, { message: this.view(m) });
  }
  protected tellItem(agent: string, item: TranscriptItem): void {
    this.emit('chat.line', agent, { item: this.shown(item) });
  }
  /** An item as reads and events carry it: a reply with the images its text names that are still kept, in order, each once. */
  private shown(item: TranscriptItem): TranscriptItem {
    if (item.kind !== 'reply') return lean(item);
    const attachments = [...new Set(refs(item.text ?? ''))].flatMap((id) => this.uploads.info(id) ?? []);
    return attachments.length ? { ...item, attachments } : item;
  }
}
