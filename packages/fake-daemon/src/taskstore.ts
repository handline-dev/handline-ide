// The fake daemon's task rows: what tasks.list and task.get answer, and the one place a row changes and the tasks topic is told.
import type { FakeInbox } from '#src/inbox.ts';
import type { Script } from '#src/script.ts';
import type { FakeRequests } from '#src/requests.ts';
import { TASK_STATE_GROUPS } from '@handline/contract';
import type {
  HistoryRow,
  LineAnswer,
  Lesson,
  Comment,
  Task,
  TaskClock,
  TaskDetail,
  TaskLook,
  TaskPR,
  TimeSegment,
} from '@handline/contract';
import { seedTasks } from '#src/seedtasks.ts';
import { changes } from '#src/history.ts';
import type { SeedCommit } from '#src/taskchanges.ts';
import { invalidParams } from '#src/errors.ts';
import { OWNER } from '#src/names.ts';
import { FOUNDER } from '#src/founder.ts';
import { waitsOn } from '#src/agentwaits.ts';
import { refs, type FakeAttachments } from '#src/attachments.ts';
import { between, tempComment } from '#src/tempview.ts';
import { lineFields } from '#src/tasklines.ts';

export class TaskFailure extends Error {
  code: 'not_found' | 'refused' | 'bad_request';
  constructor(code: 'not_found' | 'refused' | 'bad_request', message: string) {
    super(message);
    this.code = code;
  }
}

/** What the tasks need of the daemon that hosts them: to emit on a topic, and to know the agents. */
export interface Host {
  emit(topic: 'tasks' | 'for_you' | 'people', type: string, f: { title?: string; data: Record<string, unknown> }): void;
  sessions: Map<string, unknown>;
  uploads: FakeAttachments;
  inbox: FakeInbox;
  requests: FakeRequests;
  script: Pick<Script, 'proposals' | 'boardSay'>;
  /** The people on the board, whose handles a person's comment names. */
  people: { list(): { people: { key: string; handle: string | null; removed: boolean }[] } };
  /** The waited tasks put off, with their Later (putOffTasks). */
  putOffTasks(): Map<number, { until?: string; after_task?: number }>;
}
export type Row = Task & {
  body: string;
  comments?: Comment[];
  notes?: { at: string; who: string; text: string }[]; // the notes it was sent back with
  turnLog?: { at: string; who: string; text: string; turn: 'push' | 'pop'; comment?: number }[]; // turns pushed (`by → to`, the ask) and given back (`from → to`)
  turnFrom?: string; // the time the founder's turn on top is dated from
  asked?: number[]; // the comments each turn to the founder was given or moved to, kept after the turn is gone (the daemon's turn events)
  handoffLog?: { at: string; who: string; text: string }[]; // handoffs (`from → to`, the note)
  blockers: { task: number; reason: string; at?: string }[];
  /** A todo the founder opened for themselves: it asks them nothing, so it does not wait on them. */
  own?: boolean;
  clock?: TaskClock | null;
  /** The working session's to-do list; task.get serves it, and leaves it out when there is none. */
  todo?: TaskDetail['todo'];
  /** What task.time answers for it when it is not the plain queued-then-working of its delivery. */
  segments?: TimeSegment[];
  /** Story points; task.time serves it. */
  estimate?: number | null;
  /** What changed, oldest first; task.history answers it newest first. */
  history?: HistoryRow[];
  /** How a story's sub-task stands with the founder (TaskDetail.review); a seed makes one Ready. */
  review?: TaskDetail['review'];
  /** The commits that name it in their subject (task.changes), oldest first; a seed sets them. */
  commits?: SeedCommit[];
  /** What the task and its sub-tasks cost (TaskDetail.spend); a seed sets it. Only task.get serves it: a list row and a change notice carry none. */
  spend?: TaskDetail['spend'];
  /** Its pull request as GitHub has it (task.pr); a seed sets it. Without it a task that names one reads as gh logged out. */
  pull?: TaskPR;
  /** Its done lines, and the lines of its parent it covers; a seed sets them. */
  lines?: { n: number; text: string }[];
  covers?: number[];
  /** The parent's lines its newest finish answered (TaskDetail.answers); a seed sets them. */
  answers?: LineAnswer[];
};

/** The person a request opened by `from` is from; null for an agent's, whose row names the person itself (requested_by). */
const personKey = (from: string) => (from === OWNER || /^p\d+$/.test(from) ? from : null);

export class TaskStore {
  protected held: Row[] | null = null;
  private putting = false;
  /** putOffTasks as read for the views of one call (a list asks it of each task); a change to a task drops it, and a put-off set
   * through prefs comes in another call. */
  private putOff: ReturnType<Host['putOffTasks']> | null = null;
  protected nextId = 2000;
  protected host: Host;
  readonly now: () => string;
  /** The founder's read marker per task (task.seen): the highest comment number in view. */
  protected seenUpto = new Map<number, number>();
  /** Each agent's live lessons by its key, oldest first; a test or seed puts them here. */
  readonly lessons = new Map<string, Lesson[]>();
  /** Lessons removed since: still rows of their task's timeline, as the daemon's add events are. */
  protected removedLessons: Lesson[] = [];
  /** Who the write now being answered is from, so the history can say who changed what. */
  by = 'founder';

  constructor(host: Host, now: () => string) {
    this.host = host;
    this.now = now;
  }

  /** The rows; the fixtures are made on first use, when the daemon's clock is there. */
  protected get rows(): Row[] {
    if (!this.held) {
      this.held = [];
      seedTasks(this, this.now());
    }
    return this.held;
  }

  /** Every row, for a read across tasks (search). */
  all(): readonly Row[] {
    return this.rows;
  }

  protected isAgent(name: string): boolean {
    return this.host.sessions.has(name);
  }
  /** As the daemon: an agent's draft with no turn is delivered to no one. */
  protected unsentDraft(t: Row): boolean {
    return t.state === 'draft' && (t.acting ?? t.to) === t.to && this.isAgent(t.to);
  }
  /** The agent a person's word on such a draft reaches: its opener, none when a person opened it. */
  protected draftOpener(t: Row): string | null {
    return this.unsentDraft(t) && this.isAgent(t.from) ? t.from : null;
  }
  /** Checks and claims the images a write's text names; an agent names only an image some task's text already shows. */
  protected images({ text, was, field, agent }: { text: string; was: string; field: string; agent: boolean }): void {
    const shown = () =>
      new Set(
        this.rows.flatMap((r) => [r.body, ...(r.comments ?? []).map((m) => m.text), ...(r.notes ?? []).map((n) => n.text)].flatMap(refs)),
      );
    this.host.uploads.check(text, { was, field, agent, shown });
  }
  protected emit(t: Task): void {
    this.host.emit('tasks', 'task.changed', { data: t });
    // What Requests shows may move with it: the daemon tells that only when it did, the fake on every change.
    this.host.emit('for_you', 'for_you.changed', { data: {} });
  }

  /** One row per id, as the daemon's key keeps it: a scene that states a task again replaces its row (keeping when it was made), and
   *  another task under a taken id takes a free number. A closed row has its done time. */
  seed(t: Partial<Row> & Pick<Row, 'id' | 'from' | 'to' | 'title' | 'state'>): void {
    const closed = t.state === 'done' || t.state === 'discarded';
    const at = this.rows.findIndex((r) => r.id === t.id);
    const same = at >= 0 && this.rows[at].title === t.title;
    if (at >= 0 && !same) t = { ...t, id: Math.max(...this.rows.map((r) => r.id)) + 1 };
    const was = same ? this.rows[at] : undefined;
    const row: Row = {
      time_box: '2h',
      parent: null,
      created: was?.created ?? this.now(),
      ...(was?.history && { history: was.history }),
      delivered: null,
      done: null,
      hold_reason: null,
      block_reason: null,
      evidence: null,
      body: '',
      blockers: [],
      ...t,
    };
    if (same) this.rows[at] = row;
    else this.rows.push(row);
    if (closed) row.done ??= row.created;
    row.history ??= [
      { at: row.created, by: row.from, field: 'state', was: '', now: 'queued' },
      { at: row.created, by: row.from, field: 'assignee', was: '', now: row.to },
    ];
  }

  find(id: unknown): Row {
    const t = this.rows.find((r) => r.id === id);
    if (!t) throw new TaskFailure('not_found', `no task ${String(id)}`);
    return t;
  }
  /** As the daemon's task_count: the task the agent holds, and its other open tasks that are its to act on now (not a draft, not on
   * someone else's turn, not behind an open blocker). */
  taskCount(agent: string, current: number | null): number {
    return this.rows.filter(
      (t) =>
        t.to === agent &&
        this.open(t.id) &&
        (t.id === current || (t.state !== 'draft' && (t.acting ?? t.to) === t.to && !t.blockers.some((b) => this.open(b.task)))),
    ).length;
  }
  /** As the daemon's waits_on, before it looks at whether the agent works. */
  waitsOn(agent: string, current: number | null) {
    const w = waitsOn({ rows: this.rows, agent, current, open: (id) => this.open(id) });
    if (!w?.founder) return w;
    const later = this.host.putOffTasks();
    return { ...w, tasks: w.tasks!.map((t) => (later.has(t.task) ? { ...t, later: later.get(t.task) } : t)) };
  }
  /** The steps done and in all of an open task, as the daemon puts them on its holder's view. */
  steps(id: number | null) {
    const todo = id === null || !this.open(id) ? undefined : this.rows.find((r) => r.id === id)?.todo;
    return todo ? { done: todo.done, total: todo.total } : null;
  }
  protected open(id: number): boolean {
    const t = this.rows.find((r) => r.id === id);
    return !!t && t.state !== 'done' && t.state !== 'discarded';
  }
  /** As the daemon: behind the open blockers, else on the founder when a question is open to them, else nothing (the fake has no owners to wait on). */
  protected waiting(t: Row): Task['waiting'] {
    if (t.state !== 'queued' && t.state !== 'doing') return null;
    const on = t.blockers.filter((b) => this.open(b.task));
    if (on.length) {
      const tasks = on.map((b) => b.task).sort((a, b) => a - b);
      return { on: 'task', text: `blocked by ${tasks.map((id) => `T${id}`).join(', ')}`, tasks, since: on[0].at ?? t.created };
    }
    // a question open to the founder (their turn on top, or a task they were given that is not a todo of their own, which asks them
    // nothing): later while they put it off
    const top = t.turns?.at(-1);
    const asked = top?.agent === FOUNDER;
    if (!asked && (t.to !== 'human' || t.own)) return null;
    const since = asked ? (top.edited ?? top.since) : t.created;
    const later = this.laterOf(t.id);
    return later ? { on: 'later', text: 'later', tasks: [], since, later } : { on: 'founder', text: 'needs you', tasks: [], since };
  }
  /** The task's Later while the founder has it put off; putOffTasks reads the task views, which ask this again, so those read none. */
  private laterOf(id: number) {
    if (this.putting) return undefined;
    if (!this.putOff) {
      this.putting = true;
      try {
        this.putOff = this.host.putOffTasks();
      } finally {
        this.putting = false;
      }
      queueMicrotask(() => (this.putOff = null));
    }
    return this.putOff.get(id);
  }
  protected view(row: Row): Task {
    const {
      body: _b,
      comments: _m,
      notes: _n,
      blockers,
      clock,
      estimate: _e,
      todo: _todo,
      spend: _spend,
      pull: _pull,
      own: _own,
      turnLog: _turnLog,
      asked: _asked,
      turnFrom: _turnFrom,
      handoffLog: _handoffLog,
      segments: _segments,
      history: _history,
      review: _review,
      commits: _commits,
      lines: _lines,
      covers: _covers,
      answers: _answers,
      ...t
    } = row;
    const ended = t.state === 'done' || t.state === 'discarded';
    const fresh = (row.comments ?? []).filter(
      (m) => m.author !== 'human' && m.id > (this.seenUpto.get(row.id) ?? 0) && !tempComment(this.host.sessions, row, m),
    );
    const opener = this.draftOpener(row);
    return {
      ...t,
      ...(opener ? { acting: opener } : {}),
      unread: fresh.length,
      first_unread: fresh.length ? Math.min(...fresh.map((m) => m.id)) : null,
      blocked_by: blockers.filter((b) => this.open(b.task)).map((b) => b.task),
      waits: blockers.map((b) => ({ task: b.task, open: this.open(b.task) })),
      waiting: this.waiting(row),
      time: ended ? null : (clock ?? null),
      spent_usd: _spend?.usd ?? null,
      requested_by: t.my_request ? (t.requested_by ?? personKey(t.from)) : null,
    };
  }
  /** As the daemon: what a client reads to draw the state of a task another one lists. */
  protected look(id: number): TaskLook {
    const r = this.rows.find((x) => x.id === id);
    if (!r) return { state: 'unknown', waiting: null, hold_reason: null, block_reason: null, evidence: null };
    const v = this.view(r);
    return { state: v.state, waiting: v.waiting ?? null, hold_reason: v.hold_reason, block_reason: v.block_reason, evidence: v.evidence };
  }
  protected change(t: Row, patch: Partial<Row>): void {
    this.putOff = null;
    (t.history ??= []).push(...changes({ t, patch, at: this.now(), by: this.by }));
    Object.assign(t, patch);
    this.emit(this.view(t));
    // As the daemon: a discarded task blocks nothing, so it leaves every waits (a done one stays, open false).
    if (patch.state === 'discarded')
      for (const r of this.rows)
        if (r.blockers.some((b) => b.task === t.id)) this.change(r, { blockers: r.blockers.filter((b) => b.task !== t.id) });
  }

  list(p: Record<string, unknown>): { items: Task[]; more: boolean; next?: string } {
    const byClose = p.order === 'closed';
    const byDecided = p.order === 'decided';
    const keyed = byClose || byDecided;
    const since = p.decided_since === undefined ? null : String(p.decided_since);
    if (byDecided && since === null) throw invalidParams('order decided needs decided_since', 'order');
    let ids: Set<number> | null = null;
    if (p.ids !== undefined) {
      if (!Array.isArray(p.ids) || p.ids.length > 200 || !p.ids.every((n) => Number.isInteger(n)))
        throw invalidParams('ids is a list of at most 200 task numbers', 'ids');
      for (const k of ['before', 'cursor'] as const) if (p[k] !== undefined) throw invalidParams(`ids does not go with ${k}`, k);
      if (keyed) throw invalidParams(`ids does not go with order ${String(p.order)}`, 'order');
      ids = new Set(p.ids as number[]);
    }
    const limit = Math.min(Number(p.limit ?? (ids ? ids.size : 50)), 200);
    if (byClose && p.state !== 'done' && p.state !== 'discarded' && p.state !== 'closed')
      throw invalidParams('order closed needs state done, discarded or closed', 'order');
    if (p.state === 'closed' && !byClose) throw invalidParams('state closed needs order closed', 'order');
    const whole = p.state === 'open' || p.state === 'draft';
    if (keyed && p.before !== undefined) throw invalidParams(`order ${String(p.order)} pages by cursor, not before`, 'before');
    if (!keyed && p.cursor !== undefined) throw invalidParams('cursor goes with order closed or decided', 'cursor');
    const key = (r: Row) => (byDecided ? (r.decided?.at ?? '') : (r.done ?? ''));
    const from = keyed && p.cursor !== undefined ? this.keyFrom(String(p.cursor)) : null;
    const asksClosed = ['done', 'discarded', 'closed'].includes(p.state as string);
    const narrowed = ids !== null || since !== null || p.under !== undefined;
    const withClosed = p.all === true || narrowed || asksClosed;
    let rows = this.rows.filter((r) => {
      const open = r.state !== 'done' && r.state !== 'discarded';
      const owned =
        p.my_turn === true ? r.to === 'human' && ['queued', 'doing'].includes(r.state) : p.owner === undefined || r.to === p.owner;
      const inState = p.state === undefined || (TASK_STATE_GROUPS[p.state as string]?.includes(r.state) ?? r.state === p.state);
      const placed = (p.parent === undefined || r.parent === p.parent) && (p.under === undefined || this.below(Number(p.under), r));
      const picked = (!ids || ids.has(r.id)) && (p.from === undefined || r.from === p.from) && placed;
      const decided = since === null || (!!r.decided && r.decided.at >= since);
      const paged =
        (p.before === undefined || r.id < Number(p.before)) && (!from || key(r) < from.at || (key(r) === from.at && r.id < from.id));
      const kept = (withClosed || open) && owned && inState;
      return kept && picked && decided && paged;
    });
    rows = rows.sort((a, b) => (keyed ? key(b).localeCompare(key(a)) : 0) || b.id - a.id);
    const page = whole ? rows : rows.slice(0, limit);
    const last = page[page.length - 1];
    const more = !whole && rows.length > limit;
    return {
      items: page.map((r) => this.view(r)),
      more,
      ...(keyed && more && last ? { next: btoa(`${key(last)}|${last.id}`) } : {}),
    };
  }

  /** The close or decision time and id a closed- or decided-order cursor stands for. */
  private keyFrom(cursor: string): { at: string; id: number } {
    try {
      const [at, id] = atob(cursor).split('|');
      if (at !== undefined && Number(id) > 0) return { at, id: Number(id) };
    } catch {
      /* falls to the refusal */
    }
    throw invalidParams('cursor is not one this daemon gave', 'cursor');
  }

  /** Whether r is the task top or below it at any depth. */
  protected below(top: number, r: Row): boolean {
    for (let at: Row | undefined = r; at; at = at.parent === null ? undefined : this.rows.find((x) => x.id === at.parent))
      if (at.id === top) return true;
    return false;
  }

  /** Every change to a task, newest first (rows of one edit keep the order they were made in). */
  history(p: Record<string, unknown>): { task: number; rows: HistoryRow[] } {
    const t = this.find(p.task);
    return { task: t.id, rows: [...(t.history ?? [])].sort((a, b) => b.at.localeCompare(a.at)) };
  }

  get(p: Record<string, unknown>, { agent = false }: { agent?: boolean } = {}): TaskDetail {
    const t = this.find(p.task);
    const parts = (text: string) => this.host.uploads.parts(text, { agent });
    const withParts = <T extends object>(o: T, text: string) => {
      const cut = parts(text);
      return cut ? { ...o, parts: cut } : o;
    };
    // Whom a comment is written to, as the daemon reads it (addr.Lead): the person its leading mention names.
    const lead = (text: string) => /^\s*<@(?<who>human|p\d+)>/.exec(text)?.groups?.who;
    // A person's view leaves out the talk between an agent and its own temps: their comments, handoffs and turns.
    const seats = this.host.sessions;
    const shown = (m: { id: number; author: string; text: string }) => agent || !tempComment(seats, t, m);
    const passes = (n: { who: string }) => {
      const [from = '', to = ''] = n.who.split(' → ');
      return agent || !between(seats, from, to);
    };
    const comments = (t.comments ?? []).filter(shown).map((m) => {
      const to = lead(m.text);
      return withParts(to ? { ...m, to } : m, m.text);
    });
    const bodyParts = parts(t.body);
    return {
      ...this.view(t),
      body: t.body,
      review: t.review ?? null,
      spent_usd: t.spend?.usd ?? null,
      spend: t.spend ?? null,
      ...(bodyParts ? { body_parts: bodyParts } : {}),
      deliveries: t.delivered ? [{ at: t.delivered, how: 'typed', outcome: 'delivered' }] : [],
      events: [{ topic: 'tasks', type: 'task.opened', at: t.created, actor: null, agent: t.to, title: t.title, target: null, data: {} }],
      comments,
      blockers: t.blockers.map((b) => {
        const held = this.rows.find((r) => r.id === b.task);
        return { ...b, owner: held?.to ?? '', title: held?.title ?? '', ...this.look(b.task) };
      }),
      children: this.rows.filter((r) => r.parent === t.id).map((r) => r.id),
      handoffs: [],
      asker: t.from,
      discarded:
        t.state === 'discarded' ? { by: t.from, reason: t.hold_reason ?? '', at: t.done ?? this.now(), withdrew: [], batch: null } : null,
      merged_into: null,
      time: t.state === 'done' || t.state === 'discarded' ? null : (t.clock ?? null),
      ...(t.todo && t.state !== 'done' && t.state !== 'discarded' ? { todo: t.todo } : {}),
      parent_title: this.rows.find((r) => r.id === t.parent)?.title ?? null,
      ...lineFields(
        t,
        this.rows.filter((r) => r.parent === t.id),
        this.rows
          .filter((r) => r.parent === t.id)
          .map((r) => ({ id: r.id, title: r.title, owner: r.to, review: r.review ?? null, ...this.look(r.id) })),
      ),
      timeline: [
        ...(t.comments ?? [])
          .filter(shown)
          .map((m) =>
            withParts(
              { at: m.at, who: m.author, kind: 'comment' as const, text: m.text, comment: m.id, edited_at: m.edited_at ?? null },
              m.text,
            ),
          ),
        ...(t.notes ?? []).map((n) =>
          withParts({ at: n.at, who: n.who, kind: 'reject' as const, text: n.text, comment: null, edited_at: null }, n.text),
        ),
        ...(t.turnLog ?? []).filter(passes).map((n) => ({ ...n, kind: 'turn' as const, comment: n.comment ?? null, edited_at: null })),
        ...(t.handoffLog ?? []).filter(passes).map((n) => ({ ...n, kind: 'handoff' as const, comment: null, edited_at: null })),
        ...[...this.lessons.values(), this.removedLessons]
          .flat()
          .filter((l) => l.task === t.id)
          .map((l) => ({ at: l.created_at, who: l.created_by, kind: 'lesson' as const, text: l.text, comment: null, edited_at: null })),
        ...this.host.script.proposals.proposals
          .filter((p) => p.kind === 'run' && p.task === t.id && p.run)
          .map((p) => ({
            at: p.created,
            who: p.requested_by ?? p.agent,
            kind: 'run' as const,
            text: p.run!.command,
            comment: null,
            edited_at: null,
            proposal: p,
          })),
      ].sort((a, b) => a.at.localeCompare(b.at)),
    };
  }
}
