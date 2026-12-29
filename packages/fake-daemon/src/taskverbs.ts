// The verbs of the daemon's task plan (D3).
import type { Person } from '@handline/contract';
import { TaskComments, type CommentCall } from '#src/taskcomments.ts';
import { FOUNDER } from '#src/founder.ts';
import { TaskFailure, type Row } from '#src/taskstore.ts';
import { runEvidence } from '#src/runwindows.ts';

/** The states of a run proposal still waiting for its answer, as proposal.list names them: the daemon's proposed and approved files
 * read open, applying stays applying; approved is applied, which waits no more. */
const RUN_WAITS = new Set(['open', 'applying']);

/** The most turns a task carries (db.MaxTurns). */
const MAX_TURNS = 3;

/** An `@name` in a comment, as the daemon reads one (addr.MentionRe). */
const NAMED = /(?:^|[^A-Za-z0-9._@<-])@([A-Za-z0-9][A-Za-z0-9._-]*)/g;

export class TaskVerbs extends TaskComments {
  /** The agent starts a queued task: it is doing it now. */
  start(id: number): void {
    const t = this.find(id);
    if (t.state === 'queued') this.change(t, { state: 'doing' });
  }
  /** A done closes the task; a review is a task.handoff of the task itself. */
  done(p: Record<string, unknown>): string {
    const t = this.find(p.task);
    if (t.state !== 'doing' && t.state !== 'queued') throw new TaskFailure('refused', `task ${t.id} is ${t.state}, not open`);
    const evidence = String(p.evidence ?? '') || 'Done';
    this.change(t, { state: 'done', done: this.now(), evidence });
    this.host.inbox.closeAsks(t.id);
    return `task T${t.id} done`;
  }
  /** The founder goes on top with that comment, its text the ask; already on top, a new comment moves the turn to it (edited, old text in earlier).
   * `from` dates it; the day of the ask it replaces goes with that ask, the turn's wait then starting now, or on that day when it had come. */
  turnPush({ task, comment, ask, agent, from }: { task: unknown; comment: number; ask: string; agent: string; from?: string }): void {
    const t = this.find(task);
    const top = t.turns?.at(-1);
    if (top?.agent === FOUNDER) {
      const now = this.now();
      const turn = {
        ...top,
        ...(t.turnFrom && { since: t.turnFrom < now ? t.turnFrom : now }),
        ask,
        comment,
        edited: now,
        earlier: [...(top.earlier ?? []), { ask: top.ask, at: top.edited ?? top.since }],
      };
      this.change(t, { turns: [...t.turns!.slice(0, -1), turn], turnFrom: from, asked: [...(t.asked ?? []), comment] });
      return;
    }
    const turn = {
      agent: FOUNDER,
      ask,
      by: agent || t.to,
      since: this.now(),
      on_pass: null,
      evidence: null,
      edited: null,
      earlier: [],
      comment,
    };
    const log = [...(t.turnLog ?? []), { at: turn.since, who: `${turn.by} → human`, text: '', turn: 'push' as const, comment }];
    this.change(t, {
      turns: [...(t.turns ?? []), turn],
      turnFrom: from,
      acting: FOUNDER,
      turnLog: log,
      asked: [...(t.asked ?? []), comment],
    });
  }
  /** The founder's comment while their turn is on top passes it (docs/design/turns.md), unless the task is Ready for them: then it is a
   * question to its assignee and the turn stays for Approve or Send back, or it names agents but not the one below the turn. A comment with turn human puts the founder on top. */
  override comment(call: CommentCall & { recordDecision?: boolean }): number {
    const { p, op, person, agent = false, from, recordDecision = true } = call;
    const draftOpener = op === 'add' && !agent ? this.openerTurn(p) : '';
    if (op === 'add' && p.turn !== undefined && p.turn !== 'human' && !draftOpener)
      throw new TaskFailure('refused', "the fake daemon hands turns to human only, and the founder's to a draft's opener");
    const top = this.find(p.task).turns?.at(-1);
    const run = top?.on_pass === 'run' ? top : undefined; // a run proposal's turn: only its answer ends it
    const asksAgain = op === 'add' && p.turn === 'human' && agent;
    if (asksAgain && run?.by === person)
      throw new TaskFailure(
        'refused',
        `your run proposal ${run.evidence} already asks @${run.agent} on T${p.task}; its answer comes to you`,
      );
    const people = op === 'add' && !agent ? this.namedPeople(p) : { named: [], said: '' };
    const id = super.comment(call);
    this.said = people.said;
    if (draftOpener) this.openerPush({ task: p.task, comment: id, ask: String(p.text).trim(), to: draftOpener, by: person });
    else if (op === 'add' && p.turn === 'human')
      this.turnPush({ task: p.task, comment: id, ask: String(p.text).trim(), agent: agent ? person : '', from });
    else if (people.named.length) this.mentionTurns(p, id, people.named);
    else if (top && this.answersTurn(call, top) && !run) {
      const named = this.named(p.text, person);
      if (p.owner || named.length === 0 || named.includes(top.by)) {
        this.turnPop(p, recordDecision ? String(p.text).trim() : undefined);
        const t = this.find(p.task);
        if (typeof p.owner === 'string' && p.owner && !t.turns?.length) this.change(t, { acting: p.owner }); // the new assignee, not the one below
      }
    }
    return id;
  }
  /** The agent a founder's turn on a draft with no turn names, when it is the draft's opener and not its owner (turns.go: the opener acts on its own draft); '' for any other turn. */
  private openerTurn(p: Record<string, unknown>): string {
    const t = this.find(p.task);
    const idleDraft = t.state === 'draft' && !t.turns?.length;
    const toOpener = typeof p.turn === 'string' && p.turn !== 'human' && p.turn === t.from && t.from !== t.to;
    return idleDraft && toOpener ? String(p.turn) : '';
  }
  /** The opener goes on top of its draft with the founder's comment as the ask; the draft stays a draft. */
  private openerPush({ task, comment, ask, to, by }: { task: unknown; comment: number; ask: string; to: string; by: string }): void {
    const t = this.find(task);
    const turn = { agent: to, ask, by, since: this.now(), on_pass: null, evidence: null, edited: null, earlier: [], comment };
    const log = [...(t.turnLog ?? []), { at: turn.since, who: `${by} → ${to}`, text: ask, turn: 'push' as const, comment }];
    this.change(t, { turns: [turn], acting: to, turnLog: log });
  }
  /** What the last added comment's reply says of the people it named: each turn it put on, or why none. */
  said = '';
  /** As the daemon (mentionturns.go): the other people on the board a person's comment names by handle with no turn on the task yet, each
   *  to get a turn; none for a comment with a turn or a new assignee, on an ended task, or the person whose question it answers. On a task
   *  Ready for its person, waiting on a run proposal, or with no room for the turns, none either, and `said` tells why. */
  private namedPeople(p: Record<string, unknown>): { named: string[]; said: string } {
    const none = { named: [], said: '' };
    const t = this.find(p.task);
    const ended = t.state === 'done' || t.state === 'discarded';
    if ((p.turn !== undefined && p.turn !== '') || p.owner || ended) return none;
    const turns = t.turns ?? [];
    const top = turns.at(-1);
    const asker = top?.by;
    const people = this.host.people.list().people.filter((x) => !x.removed && x.handle);
    const handles = new Set([...String(p.text).matchAll(NAMED)].map((m) => m[1].replace(/[.-]+$/, ''))); // in the text's order
    const named = [...handles]
      .flatMap((h) => people.filter((x) => x.handle === h).map((x) => x.key))
      // every person's connection is the owner's in the fake, so the writer is the founder
      .filter((k) => k !== FOUNDER && k !== asker && !turns.some((u) => u.agent === k));
    if (!named.length) return none;
    const why = t.review?.ready
      ? `T${t.id} is Ready for <@${t.acting}>: their Approve or Send back comes first`
      : this.runWaits(top)
        ? `T${t.id} waits on a run proposal's Allow or Deny`
        : turns.length + named.length > MAX_TURNS
          ? `T${t.id} would carry more than ${MAX_TURNS} turns`
          : '';
    return why ? { named: [], said: `; no one named gets a turn: ${why}` } : { named, said: '' };
  }
  /** Each person named gets a turn of their own on top, asked by the founder, the comment its ask; the founder's own turn stays under them. */
  private mentionTurns(p: Record<string, unknown>, comment: number, named: string[]): void {
    const t = this.find(p.task);
    const since = this.now();
    const ask = String(p.text).trim();
    const turns = named.map((agent) => ({
      agent,
      ask,
      by: FOUNDER,
      since,
      on_pass: null,
      evidence: null,
      edited: null,
      earlier: [],
      comment,
    }));
    const log = named.map((k) => ({ at: since, who: `${FOUNDER} → ${k}`, text: '', turn: 'push' as const, comment }));
    this.change(t, { turns: [...(t.turns ?? []), ...turns], acting: named.at(-1), turnLog: [...(t.turnLog ?? []), ...log] });
    this.said = named.map((k) => `, and it waits on <@${k}>`).join('');
  }
  /** people.list's waits between `viewer` and `other`: the open tasks one asked for whose top turn is the other's, not put off. A task
   *  is asked for by the person who opened it, else the founder, whom every agent's task answers to in the fake. */
  waitsBetween(viewer: string, other: string, later = this.host.putOffTasks()): NonNullable<Person['waits']> {
    const askerOf = (t: Row) => (/^p\d+$/.test(t.from) ? t.from : FOUNDER);
    const ids = (asker: string, on: string) =>
      this.all()
        .filter((t) => askerOf(t) === asker && this.waitingTurn(t) === on && !later.has(t.id))
        .map((t) => t.id);
    return { on_you: ids(other, viewer), on_them: ids(viewer, other) };
  }
  /** The task waits visible to the founder on People. */
  peopleWaitIds(): number[] {
    const later = this.host.putOffTasks();
    return this.host.people.list().people.flatMap((person) => {
      if (person.removed || person.key === FOUNDER) return [];
      const waits = this.waitsBetween(FOUNDER, person.key, later);
      return [...waits.on_you, ...waits.on_them];
    });
  }
  protected override change(task: Row, patch: Partial<Row>): void {
    const previousTurn = this.waitingTurn(task);
    super.change(task, patch);
    const currentTurn = this.waitingTurn(task);
    if (
      previousTurn !== currentTurn &&
      this.host.people.list().people.some((person) => !person.removed && (person.key === previousTurn || person.key === currentTurn))
    )
      this.host.emit('people', 'people.changed', { data: {} });
  }
  private waitingTurn(task: Row): string | undefined {
    return task.state === 'done' || task.state === 'discarded' ? undefined : task.turns?.at(-1)?.agent;
  }
  /** Whether a person's added comment answers the founder's turn on top, on a task not Ready. */
  private answersTurn({ p, op, agent = false }: CommentCall, top: { agent: string } | undefined): boolean {
    return op === 'add' && !agent && !this.find(p.task).review?.ready && top?.agent === FOUNDER;
  }
  /** The founder gives their turn back to whoever pushed it. */
  turnPop(p: Record<string, unknown>, answer?: string): void {
    const t = this.find(p.task);
    const top = t.turns?.at(-1);
    if (top?.agent !== FOUNDER) throw new TaskFailure('refused', `task ${t.id} is not the founder's turn`);
    if (t.review?.ready) throw new TaskFailure('refused', `T${t.id} is Ready for you: answer it with Approve or Send back`);
    if (this.runWaits(top))
      throw new TaskFailure(
        'refused',
        `T${t.id} waits on run proposal ${top.evidence}: its Allow or Deny answers it, or <@${top.by}> withdraws it`,
      );
    this.give(t, answer);
  }
  /** Whether `top` is a run proposal's turn whose proposal still waits for its Allow or Deny. */
  private runWaits(top: { on_pass: string | null; evidence: string | null } | undefined): boolean {
    return (
      top?.on_pass === 'run' &&
      this.host.script.proposals.proposals.some((x) => runEvidence(x.id) === top.evidence && RUN_WAITS.has(x.state))
    );
  }
  /** As the daemon: run proposal `pid`'s turn on `task` comes off with its answer (Allow, Deny or a withdraw) and the task goes back to
   * its agent; under another turn it just goes. */
  endRunTurn(task: number, pid: number): string | undefined {
    const t = this.rows.find((r) => r.id === task);
    const turns = t?.turns ?? [];
    const at = turns.map((u) => u.on_pass === 'run' && u.evidence === runEvidence(pid)).lastIndexOf(true);
    if (!t || at < 0) return;
    if (at === turns.length - 1) {
      this.give(t);
      return turns[at].by;
    }
    this.change(t, { turns: turns.filter((_, i) => i !== at) });
  }
  /** The founder's turn on top goes back to whoever pushed it. */
  protected give(t: Row, answer?: string): void {
    const top = t.turns!.at(-1)!;
    const log = [...(t.turnLog ?? []), { at: this.now(), who: `human → ${top.by}`, text: '', turn: 'pop' as const }];
    const back = this.openerAsked(t) && t.turns!.length === 1 ? t.to : top.by; // a draft goes back to no one: its opener is told
    const decided = answer && { at: this.now(), ask: top.ask, asked_by: top.by, answer };
    this.change(t, { turns: t.turns!.slice(0, -1), acting: back, turnLog: log, ...(decided ? { decided } : {}) });
  }
  /** As the daemon: a draft whose turns rest on the agent that opened it, who asked a person on it; it stays a draft. */
  protected openerAsked(t: Row): boolean {
    return t.state === 'draft' && this.isAgent(t.from) && this.isAgent(t.to) && t.turns?.[0]?.by === t.from;
  }
  /** Anyone may reopen a done task, as the daemon lets them; a discarded one comes back as a draft. */
  reopen(p: Record<string, unknown>): void {
    const t = this.find(p.task);
    if (t.state !== 'done' && t.state !== 'discarded') throw new TaskFailure('refused', `task T${t.id} is not done - nothing to reopen`);
    this.archiveResult(t);
    this.change(t, { state: t.state === 'done' ? 'queued' : 'draft', done: null, evidence: null, hold_reason: null });
  }
  /** Queue or draft a list: the whole call is refused if any of them is in the wrong state. */
  move(p: Record<string, unknown>, from: readonly string[], to: 'draft' | 'queued'): void {
    const rows = ((p.tasks as number[]) ?? []).map((id) => this.find(id));
    const bad = rows.find((t) => !from.includes(t.state));
    if (bad) throw new TaskFailure('refused', `task ${bad.id} is ${bad.state}, not ${from.join(' or ')}`);
    for (const t of rows) this.change(t, { state: to, turns: [], acting: t.to }); // a draft is nobody's turn; Run answers its opener's question
  }
  discard(p: Record<string, unknown>): void {
    const t = this.find(p.task);
    if (t.state === 'done' || t.state === 'discarded') throw new TaskFailure('refused', `task ${t.id} is ${t.state}`);
    this.discardMany([{ task: t.id, reason: p.reason }]);
  }
  discardMany(items: { task: unknown; reason: unknown }[]): void {
    const dropped = items.map(({ task, reason }) => ({ row: this.find(task), reason: String(reason ?? '').trim() || 'Discarded' }));
    for (const { row, reason } of dropped) {
      this.change(row, { state: 'discarded', done: this.now(), hold_reason: reason });
      this.host.inbox.closeAsks(row.id);
    }
    for (const task of this.all()) {
      if (task.state === 'done' || task.state === 'discarded') continue;
      const blockers = dropped.filter(({ row }) => task.blockers.some((block) => block.task === row.id));
      if (!blockers.length) continue;
      if (task.state === 'draft') {
        this.emit(this.view(task));
        continue;
      }
      const reporter = task.reporter ?? task.from;
      const actor = reporter === 'human' ? FOUNDER : reporter;
      const text = `T${task.id} waits on ${blockers.map(({ row, reason }) => `T${row.id} (${reason})`).join(', ')}, which ${this.by} discarded. Decide whether to unblock it or discard the task.`;
      const turns = [...(task.turns ?? [])];
      const existing = turns.findIndex((turn) => turn.agent === actor);
      const liftDeferred = existing >= 0 && existing === turns.length - 1 && !this.isAgent(actor) && !!task.turnFrom;
      if (existing >= 0 && !this.isAgent(actor)) {
        let since = turns[existing].since;
        if (liftDeferred) since = task.turnFrom! < this.now() ? task.turnFrom! : this.now();
        turns[existing] = { ...turns[existing], ask: `${turns[existing].ask}\n${text}`, since };
      }
      const acting = task.acting ?? (task.to === 'human' ? FOUNDER : task.to);
      const base = task.to === 'human' ? FOUNDER : task.to;
      const alreadyOnTask = existing >= 0 || base === actor || acting === actor;
      const canHold = !turns.some((turn) => turn.on_pass === 'held') && turns.length < MAX_TURNS;
      if (!alreadyOnTask && canHold) {
        turns.push({
          agent: actor,
          ask: text,
          by: this.by,
          since: this.now(),
          on_pass: 'held',
          evidence: null,
          edited: null,
          earlier: [],
          comment: null,
        });
      }
      if (this.isAgent(actor) && actor !== this.by) this.host.script.boardSay(actor, text);
      this.change(task, {
        turns,
        ...(liftDeferred && { turnFrom: undefined }),
        acting: turns.at(-1)?.agent ?? task.acting ?? task.to,
        ...(task.state === 'doing' && { state: 'queued' }),
      });
    }
  }
  /** Take a doing task back to queued; the daemon takes no target and no reason. */
  release(p: Record<string, unknown>): void {
    if ('to' in p) throw new TaskFailure('bad_request', 'task.release takes no to');
    const t = this.find(p.task);
    if (t.state !== 'doing') throw new TaskFailure('refused', `task ${t.id} is ${t.state}, not doing`);
    this.change(t, { state: 'queued' });
  }
  merge(p: Record<string, unknown>): void {
    const into = this.find(p.into);
    const rows = ((p.tasks as number[]) ?? []).map((id) => this.find(id));
    if (rows.some((t) => t.id === into.id)) throw new TaskFailure('refused', 'a task cannot be folded into itself');
    for (const t of rows) {
      this.change(t, { state: 'discarded', done: this.now(), hold_reason: `folded into ${into.id}` });
      for (const dependent of this.all()) {
        if (!dependent.blockers.some((block) => block.task === t.id)) continue;
        const blockers = dependent.blockers.filter((block) => block.task !== t.id);
        if (dependent.id !== into.id && !blockers.some((block) => block.task === into.id))
          blockers.push({ task: into.id, reason: '', at: this.now() });
        this.change(dependent, { blockers });
      }
    }
  }
}
