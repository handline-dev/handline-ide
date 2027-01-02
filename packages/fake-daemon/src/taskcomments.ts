// The fake daemon's task comments: the comments on a row, the asks to the founder they raise, and who was told.
import type { Comment, CommentFile, CommentReader, MacAsk, MachineNeed, Prompt, RequestsViewRow, WarningAnswer } from '@handline/contract';
import { needWarnings } from '#src/disklow.ts';
import { refs } from '#src/attachments.ts';
import { promptRows } from '#src/promptrows.ts';
import type { Session } from '#src/session.ts';
import { TaskFailure, TaskStore, type Row } from '#src/taskstore.ts';
import { FOUNDER } from '#src/founder.ts';

/** Why task.comment.recipients names an agent. */
type Why = 'asked' | 'assignee' | 'owner' | 'last_writer';

/** A comment written to the founder, as the daemon reads it: it opens with the founder's mention (addr.Lead). */
const TO_FOUNDER = /^\s*<@human>/;

/** An `@name` in a comment, as the daemon reads it: at the start or after a character that is not part of a name. */
const NAMED = /(?:^|[^A-Za-z0-9._@-])@([A-Za-z0-9][A-Za-z0-9._-]*)/g;

/** A comment added, edited or deleted on the task `p.task` by `person`; `from`, the time the turn it gives the founder is dated from. */
export type CommentCall = { p: Record<string, unknown>; op: 'add' | 'edit' | 'delete'; person: string; agent?: boolean; from?: string };

export interface Pending {
  task: number | null;
  title: string;
  kind: 'allow' | 'decide' | 'ask' | 'warning';
  source?: 'task' | 'comment' | 'prompt' | 'proposal' | 'machine' | 'macos' | 'offline_device';
  id?: string;
  agent?: string | null;
  ask?: string | null;
  warning?: {
    kind: 'disk' | 'slow' | 'login' | 'github' | 'signin' | 'delivery' | 'undelivered' | 'notice';
    account?: string;
    agent?: string;
    machine?: string;
    slow?: MachineNeed['slow'];
    stall?: boolean;
    /** github: the device's name and the account there; reason is also a signin warning's, with its email. */
    machine_name?: string;
    login?: string;
    reason?: 'ended' | 'suspended';
    email?: string;
  } | null;
  items: number[];
  /** The open tasks that wait on this row's task. */
  holds?: number[];
  unread: number;
  first_unread: number | null;
  last_at: string;
  prompt?: Prompt;
  /** When its newest ask was made, last_at when not given; the time its agent dated it from. Neither is in an answer. */
  asked?: string;
  from?: string;
  macos?: MacAsk;
  offline_device?: RequestsViewRow['offline_device'];
}

export class TaskComments extends TaskStore {
  /** The daemon's own warnings in Requests (a login gone, weekly use about to be lost); a seed puts them in. */
  readonly warnings: Pending[] = [];
  /** The warnings of refused sign-ins, as they stand now. */
  accountWarnings: (person: string) => Pending[] = () => [];
  /** What waits on a task, by task: a seed puts it in, and a founder's turn row on that task carries it. */
  readonly holds = new Map<number, number[]>();
  /** The warnings the founder dismissed, by id and since: one that happens again is shown again. */
  private readonly dismissed = new Set<string>();
  /** The answers to warnings on a person's turn and who gave each, oldest first, as the daemon's warning_answer events keep them. */
  readonly answers: { by: string; warning: WarningAnswer }[] = [];

  /** task.comment.recipients, as the daemon: `@` names get it only. Otherwise the holder, plus the owner when sent now or by the founder
   *  on a task no agent holds; the founder's on their own task goes to the last agent that commented, and on an agent's draft with no
   *  turn to its opener only. Never the writer. */
  recipients(p: Record<string, unknown>, person: string): { recipients: { agent: string; why: Why }[] } {
    const t = this.find(p.task);
    const founder = !this.isAgent(person);
    const top = t.turns?.at(-1);
    const back = founder && top?.agent === FOUNDER;
    const acting = back ? top.by : (t.acting ?? t.to);
    // a seat at work holds it: the founder's words are for the seat to answer, and the agent it stands in for is told them too
    const along = founder ? this.standsInFor(acting) : '';
    const seat = (n: string) => (along && n === along ? acting : n);
    const named = this.named(p.text, person, seat);
    if (named.length === 0 && founder && !back && this.unsentDraft(t)) {
      const opener = this.draftOpener(t);
      return { recipients: opener ? [{ agent: opener, why: 'owner' }] : [] };
    }
    const last =
      named.length === 0 && founder && acting === person
        ? ([...(t.comments ?? [])].reverse().find((m) => m.author !== person && this.isAgent(m.author))?.author ?? '')
        : '';
    const listed = (named.length === 0 ? [t.from, acting] : []).map(seat);
    const unheld = founder && !this.isAgent(acting);
    const seen = new Set<string>(['', person, 'human', FOUNDER]);
    const recipients: { agent: string; why: Why }[] = [];
    for (const agent of [...listed, ...named, last]) {
      if (seen.has(agent)) continue;
      seen.add(agent);
      const asked = named.includes(agent);
      const involved = agent === acting || agent === last;
      if (!(p.now === true || asked || involved || unheld)) continue;
      recipients.push({ agent, why: asked ? 'asked' : agent === last ? 'last_writer' : agent === acting ? 'assignee' : 'owner' });
    }
    if (along && recipients.some((r) => r.agent === acting) && !recipients.some((r) => r.agent === along))
      recipients.push({ agent: along, why: 'owner' });
    return { recipients };
  }

  /** The agent a seat at work stands in for, "" for anyone else. */
  private standsInFor(name: string): string {
    const s = this.host.sessions.get(name) as { fx?: { task?: unknown; view?: { hired_from?: string } } } | undefined;
    return s?.fx?.task ? (s.fx.view?.hired_from ?? '') : ''; // at work: a seat with no task stands in for no one
  }

  /** The agents a comment names with `@`, as `seat` maps them, never its writer. */
  named(text: unknown, person: string, seat = (n: string) => n): string[] {
    return [...new Set([...String(text).matchAll(NAMED)].map((m) => seat(m[1].replace(/[.-]+$/, ''))))].filter(
      (n) => this.isAgent(n) && n !== person,
    );
  }

  /** task.seen: the marker moves forward to `upto`, by default the task's newest comment, and never back; a task with no comments is marked too. */
  seen(p: Record<string, unknown>, viewer = FOUNDER): void {
    const t = this.find(p.task);
    const newest = (t.comments ?? []).reduce((n, m) => Math.max(n, m.id), 0);
    const upto = typeof p.upto === 'number' ? p.upto : newest;
    if (upto > (this.seenUpto.get(t.id) ?? -1)) {
      this.seenUpto.set(t.id, upto);
      this.emit(this.view(t));
    }
    this.host.requests.markSeen(t.id, viewer);
  }

  /** warning.dismiss: the warning leaves requests.view and the dismissal is kept; false when there is no warning by that id. A
   *  second dismissal is accepted and keeps nothing. */
  dismissWarning(id: string, by: string): boolean {
    const w = this.allWarnings().find((x) => x.id === id && x.source !== 'macos');
    if (!w) return false;
    const kept = `${id} ${w.last_at}`;
    if (!this.dismissed.has(kept)) {
      this.host.emit('for_you', 'for_you.closed', { title: w.title, data: { kind: 'machine', id } });
      this.answers.push({ by, warning: { id, title: w.title, answer: 'dismissed', at: this.now() } });
    }
    this.dismissed.add(kept);
    return true;
  }

  /** What waits on the founder, by task, newest first. */
  pending(person: string): Pending[] {
    const strength = { warning: 1, ask: 2, decide: 3, allow: 4 };
    const prompts = promptRows(this.host.sessions.values() as Iterable<Session>, this.host.inbox.prompts);
    const answer = new Map<string, Pending>();
    const said = new Map<number, string>(); // an inbox item's first line: the ask a run beside it leaves on the row
    for (const i of this.host.inbox.list({ unread: true, limit: 500 }).items) {
      said.set(i.id, String(i.title).split('\n')[0]);
      const kind = i.kind === 'ask' ? 'ask' : i.kind === 'decision' ? 'decide' : null;
      if (!kind) continue;
      const key = i.task === null ? `item:${i.id}` : `task:${i.task}`;
      const row = answer.get(key);
      if (row) {
        row.items.push(i.id);
        if (strength[kind] > strength[row.kind]) row.kind = kind;
        if (i.created > row.last_at) row.last_at = i.created;
        continue;
      }
      const t = i.task === null ? null : this.rows.find((r) => r.id === i.task);
      const v = t ? this.view(t) : null;
      answer.set(key, {
        task: i.task,
        title: t?.title ?? i.title,
        kind,
        source: i.task !== null ? 'task' : 'comment',
        id: String(i.task ?? i.id),
        agent: i.agent,
        ask: null,
        warning: null,
        items: [i.id],
        unread: v?.unread ?? 0,
        first_unread: v?.first_unread ?? null,
        last_at: i.created,
      });
    }
    // A proposal waiting for the founder is its own row to allow, as the daemon lists it (open, never applying), and so is a run he
    // started while it runs (requests.view lists it apart, in no count). A waiting run proposal on a task is that task's row: it stands
    // for the turn it put there.
    for (const p of this.host.script.proposals.visibleTo(person).filter((x) => x.state === 'open' || x.run?.state === 'running')) {
      const task = p.kind === 'run' && p.task ? p.task : null;
      const running = p.state !== 'open';
      const key = task !== null && !running ? `task:${task}` : `proposal:${p.id}`;
      const row = answer.get(key);
      const asks = { kind: 'allow' as const, source: 'proposal' as const, id: String(p.id), agent: p.agent };
      if (row) {
        const ask = row.ask ?? said.get(row.items[0]) ?? null; // the other ask stays the row's line, the run its proposal
        Object.assign(row, asks, { ask, last_at: p.created > row.last_at ? p.created : row.last_at });
        continue;
      }
      const t = task === null ? undefined : this.rows.find((r) => r.id === task);
      const v = t && !running ? this.view(t) : undefined;
      answer.set(key, {
        task,
        title: t?.title ?? p.title,
        ...asks,
        ask: null,
        warning: null,
        items: [],
        unread: v?.unread ?? 0,
        first_unread: v?.first_unread ?? null,
        last_at: p.created,
      });
    }
    // The founder's turn on a task is a row to decide, its ask the first line of what was asked.
    for (const t of this.rows) {
      if (t.state === 'done' || t.state === 'discarded') continue;
      const top = t.turns?.at(-1);
      const v = this.view(t);
      if (top?.agent !== FOUNDER || top.on_pass === 'run') continue; // a run proposal's turn: its proposal's row stands for it
      const asked = top.edited ?? top.since;
      const line = [t.review?.ready ? t.review.summary?.line : '', top.ask.split('\n')[0]].filter(Boolean).join('\n\n') || null;
      const row = answer.get(`task:${t.id}`);
      // As the daemon: a row an inbox item made still says what the turn asks.
      if (row) Object.assign(row, { asked: asked > row.last_at ? asked : row.last_at, ask: row.ask ?? line });
      else
        answer.set(`task:${t.id}`, {
          task: t.id,
          title: t.title,
          kind: 'decide',
          source: 'task',
          id: String(t.id),
          agent: top.by,
          ask: line,
          holds: this.holds.get(t.id) ?? [],
          warning: null,
          items: [],
          unread: v.unread ?? 0,
          first_unread: v.first_unread ?? null,
          last_at: top.since,
          asked,
          from: t.turnFrom,
        });
    }
    // As the daemon: an ask on a draft is left out while its story has a row, which asks for the draft's Run; a warning about a draft
    // waits until it is queued.
    for (const [key, r] of answer) if (this.storyStands(r.task, answer)) answer.delete(key);
    const shown = this.allWarnings(person).filter((w) => !this.dismissed.has(`${w.id} ${w.last_at}`) && !this.isDraft(w.task));
    return [...answer.values(), ...prompts, ...shown]
      .map((r) => ({ ...r, holds: r.holds ?? [] }))
      .sort((a, b) => b.last_at.localeCompare(a.last_at));
  }

  private allWarnings(person = FOUNDER): Pending[] {
    return [...needWarnings(this.host.admin.machineNeeds), ...this.accountWarnings(person), ...this.warnings];
  }

  private isDraft(task: number | null | undefined): boolean {
    return task != null && this.rows.some((r) => r.id === task && r.state === 'draft');
  }

  /** Whether task is a draft whose story (its parent) has a row of answer. */
  private storyStands(task: number | null, answer: Map<string, Pending>): boolean {
    const t = task === null ? undefined : this.rows.find((r) => r.id === task);
    return t?.state === 'draft' && t.parent !== null && answer.has(`task:${t.parent}`);
  }

  comment({ p, op, person, agent = false }: CommentCall): number {
    const t = this.find(p.task);
    const comments = (t.comments ??= []);
    if (op === 'add') {
      const { files, keep } = this.host.uploads.stageCommentFiles(p.files);
      this.images({ text: String(p.text), was: '', field: 'text', agent });
      if (p.reply !== undefined && !comments.some((m) => m.id === p.reply))
        throw new TaskFailure('refused', `comment ${String(p.reply)} does not exist`);
      if (p.revises !== undefined) this.checkRevises(t, Number(p.revises), person);
      keep();
      const comment = this.addComment(t, {
        author: person,
        text: String(p.text),
        ...(p.reply === undefined ? {} : { reply_to: Number(p.reply) }),
        ...(p.revises === undefined ? {} : { revises: Number(p.revises) }),
        ...(files.length ? { files } : {}),
      });
      this.askFor(t, comment, { adding: true });
      return comment.id;
    }
    const i = comments.findIndex((m) => m.id === p.comment);
    if (i < 0) throw new TaskFailure('refused', `comment ${String(p.comment)} does not exist`);
    if (op === 'edit') {
      this.images({ text: String(p.text), was: comments[i].text, field: 'text', agent });
      (t.history ??= []).push({
        at: this.now(),
        by: person,
        field: 'comment',
        was: comments[i].text,
        now: String(p.text),
        comment: comments[i].id,
      });
      comments[i] = { ...comments[i], text: String(p.text) };
      this.askFor(t, comments[i], { adding: false });
    } else {
      if (t.turns?.some((turn) => turn.comment === p.comment))
        throw new TaskFailure(
          'refused',
          `comment ${String(p.comment)} is what a turn on T${t.id} asks: edit it instead; the turn comes off with its answer`,
        );
      (t.history ??= []).push({ at: this.now(), by: person, field: 'comment', was: comments[i].text, now: '', comment: comments[i].id });
      this.askFor(t, comments[i], { adding: false, gone: true });
      const { id: gone, revises } = comments[i];
      for (const [j, m] of comments.entries())
        if (m.revises === gone) comments[j] = revises === undefined ? { ...m, revises: undefined } : { ...m, revises };
      comments.splice(i, 1);
    }
    return comments[i]?.id ?? 0;
  }

  protected addComment(t: Row, fields: Omit<Comment, 'id' | 'task' | 'at'>): Comment {
    const comments = (t.comments ??= []);
    const lastUsed = (t.history ?? []).reduce((last, row) => Math.max(last, row.comment ?? 0), 0);
    const id = comments.reduce((last, comment) => Math.max(last, comment.id), lastUsed) + 1;
    const at = this.now();
    const comment = { ...fields, id, task: t.id, at };
    comments.push(comment);
    (t.history ??= []).push({ at, by: fields.author, field: 'comment', was: '', now: fields.text, comment: id });
    return comment;
  }

  /** As the daemon: a comment revises only the caller's own comment on the task, and only its newest version. */
  private checkRevises(t: Row, mid: number, person: string): void {
    const m = (t.comments ?? []).find((x) => x.id === mid);
    if (!m) throw new TaskFailure('refused', `T${t.id} has no comment ${mid} to revise`);
    if (m.author !== person) throw new TaskFailure('refused', `comment ${mid} is ${m.author}'s: you revise only a comment of your own`);
    let newest = mid;
    for (let next = t.comments?.find((x) => x.revises === newest); next; next = t.comments?.find((x) => x.revises === newest))
      newest = next.id;
    if (newest !== mid) throw new TaskFailure('refused', `comment ${mid} is revised already: revise its newest version, comment ${newest}`);
  }

  /** The ask to the founder that comment `m` raised, kept as the comment reads now: an ask an agent's comment to the founder opened before
   * comments stopped asking stays open. The founder writing on the task answers it. */
  protected askFor(t: Row, m: Comment, { adding, gone = false }: { adding: boolean; gone?: boolean }): void {
    const inbox = this.host.inbox;
    if (!this.isAgent(m.author)) return adding ? inbox.closeAsks(t.id) : undefined;
    const open = inbox.askOf(t.id, m.id);
    const want = !gone && TO_FOUNDER.test(m.text);
    if (want && open) inbox.retext(open, m.text);
    else if (open) inbox.close(open);
  }

  /** Where the tell of a founder's comment stands for each agent it was told to, as the daemon reports it (Comment.readers). */
  setReaders(task: number, comment: number, readers: CommentReader[]): void {
    const m = this.find(task).comments?.find((x) => x.id === comment);
    if (!m) throw new TaskFailure('refused', `comment ${comment} does not exist`);
    m.readers = readers;
  }

  /** A comment that carries files, as `hl task comment add --file` leaves it. */
  commentWithFiles({ task, author, text, files }: { task: number; author: string; text: string; files: CommentFile[] }): number {
    const id = this.comment({ p: { task, text }, op: 'add', person: author });
    const m = this.find(task).comments!.find((x) => x.id === id)!;
    m.files = files;
    return id;
  }
  /** How many briefs and comments name image id, or carry it as a comment's file: attachment.remove's count. */
  naming(id: string): number {
    let n = 0;
    for (const t of this.rows) {
      if (refs(t.body).includes(id)) n++;
      for (const m of t.comments ?? []) if (refs(m.text).includes(id) || m.files?.some((f) => f.id === id)) n++;
    }
    return n;
  }
  /** Every comment's files through mark, so one the founder removed reads gone and removed. */
  remark(mark: (f: CommentFile) => CommentFile): void {
    for (const t of this.rows) for (const m of t.comments ?? []) if (m.files) m.files = m.files.map(mark);
  }
}
