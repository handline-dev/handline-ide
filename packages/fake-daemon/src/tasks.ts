// The fake daemon's tasks: the rows `tasks.list` and `task.get` answer and the writes that change them, on the tasks topic.
// A task the founder asks for starts as `queued`; withdrawing or cancelling one that has not been delivered discards it.
import { OWNER } from '#src/names.ts';
import { invalidParams } from '#src/errors.ts';
import { fieldsOf } from '#src/history.ts';
import { tagsOf } from '#src/tags.ts';
import { TaskFailure, type Row } from '#src/taskstore.ts';
import { TaskReviews } from '#src/taskreviews.ts';
import { hiredFrom } from '#src/tempview.ts';

import type { Lesson } from '@handline/contract';

export { TaskFailure };
/** The headings the daemon's launch prompt puts over an agent's lessons and a person's (db.Section), counted in their bytes. */
const LESSONS_HEADING =
  "# What you learned (your lessons)\nFrom the owner's notes when they sent your work back. Apply them to every task.";
const FOUNDER_HEADING =
  "# The owner's preferences\nWhat the owner said they want, kept by the agents who work for them. Follow them on every task.";
const isPerson = (key: string) => /^p\d+$/.test(key);

export class FakeTasks extends TaskReviews {
  readonly briefWriters = new Map<number, { identity: string; name: string }>();
  readonly commentWriters = new Map<string, { identity: string; name: string }>();

  seedWriter(name: string | undefined): { identity: string; name: string } | undefined {
    if (name === 'human') return { identity: OWNER, name };
    if (name && /^p\d+$/.test(name)) return { identity: name, name };
    return undefined;
  }

  checkWords(writer: { identity: string; name: string } | undefined, identity: string): void {
    if (writer && writer.identity !== identity)
      throw new TaskFailure('refused', `this is ${writer.name}'s own message and stays as they wrote it: add a comment instead`);
  }
  /** Rule scopes by lesson id and the last scoped roster by owner. */
  readonly ruleScopes = new Map<number, readonly string[]>();
  readonly ruleRosters = new Map<string, ReadonlySet<string>>();
  /** Stored rule text when it differs from the reply's text, for the section byte count. */
  readonly storedRuleText = new Map<number, string>();

  constructor(...args: ConstructorParameters<typeof TaskReviews>) {
    super(...args);
    this.deviceMoves.touch = (task) => this.touch(task);
  }

  /** The task methods this fake answers. */
  serves(method: string): boolean {
    return SERVED.has(method);
  }
  /** Whether hello lists the method: every method that is not a task one, and the task ones this serves. */
  lists(method: string): boolean {
    return !/^tasks?\./.test(method) || this.serves(method) || /^task\.(request|none|send_now)$/.test(method); // served by the requests and admin modules
  }
  /** lessons.list: an agent's live lessons and the bytes the launch prompt's section takes. */
  lessonsOf(named: string, ownerRules: boolean): { agent: string; items: Lesson[]; bytes: number; cap: number } {
    const target = named === 'human' ? OWNER : named; // human: an alias of the person's key
    const sessions = this.host.sessions;
    const from = hiredFrom(sessions, target);
    const ownerOf = (key: string) => sessions.get(key)?.fx.view?.owner ?? OWNER;
    const owner = ownerOf(target);
    const learns = from && owner === ownerOf(from) ? from : target;
    if (ownerRules && !sessions.has(target)) {
      throw invalidParams("name an agent to review its owner's rules", 'agent');
    }
    const agent = ownerRules ? owner : learns;
    const inventory = this.lessons.get(agent) ?? [];
    const items =
      ownerRules && this.ruleRosters.get(owner)?.has(learns)
        ? inventory.filter(({ id }) => {
            const scope = this.ruleScopes.get(id);
            return !scope?.length || scope.includes('all') || scope.includes(learns);
          })
        : inventory;
    const person = isPerson(agent);
    const lines = items.map((l) => `\n- ${this.storedRuleText.get(l.id) ?? l.text}${l.task ? ` (T${l.task})` : ''}`).join('');
    const head = person ? FOUNDER_HEADING : LESSONS_HEADING;
    const bytes = items.length ? new TextEncoder().encode(head + lines).length : 0;
    return { agent, items, bytes, cap: person ? 24 * 1024 : 3072 };
  }

  /** The exact commands the founder always allows each agent (access.list): the architect has two. */
  readonly allowRules = new Map<string, { rule: string; at: string }[]>([
    [
      'handline.architect',
      [
        { rule: 'Bash(pnpm --dir apps/web test)', at: '2026-11-20T09:00:00Z' },
        { rule: 'Bash(go test ./internal/reads/)', at: '2026-11-24T15:30:00Z' },
      ],
    ],
  ]);

  /** lesson.remove: false when no live lesson has that id. */
  removeLesson(id: number): boolean {
    for (const [agent, items] of this.lessons) {
      const gone = items.find((l) => l.id === id);
      if (gone) {
        this.lessons.set(
          agent,
          items.filter((l) => l !== gone),
        );
        this.removedLessons.push(gone);
        return true;
      }
    }
    return false;
  }

  create(p: Record<string, unknown>, person: string, caller: boolean | { agent: boolean; identity: string } = false): number {
    const agent = typeof caller === 'boolean' ? caller : caller.agent;
    const owner = String(p.owner ?? '');
    if (owner !== 'human' && !this.isAgent(owner)) throw new TaskFailure('bad_request', `no agent ${owner}`);
    if (typeof p.title !== 'string' || !p.title.trim()) throw new TaskFailure('bad_request', 'a task needs a title');
    if (p.draft !== undefined && typeof p.draft !== 'boolean') throw invalidParams('draft is true or false', 'draft');
    if (p.draft === true && owner === 'human')
      throw new TaskFailure('refused', "only an agent's task can be a draft: a draft waits for someone to queue it");
    this.images({ text: String(p.body ?? ''), was: '', field: 'body', agent });
    const tags = tagsOf(p.tags, 'tags');
    const place = this.placement(p, person, agent);
    const blocker = typeof p.blocked_by === 'number' ? this.find(p.blocked_by).id : null;
    if (blocker !== null) this.refuseStoryWait(place.request, blocker);
    const id = this.nextId++;
    const request = place.story ? id : place.request;
    this.seed({
      id,
      from: person,
      ...(typeof p.reporter === 'string' && { reporter: p.reporter }),
      to: owner,
      own: !agent && owner === 'human',
      // As the daemon: a task the owner opens with no parent is a request of its own.
      my_request: !!place.story,
      ...(request !== null && { request }),
      ...(place.story && { ownPart: 'open' as const }),
      requested_by: agent ? null : typeof caller === 'boolean' ? OWNER : caller.identity,
      title: p.title,
      ...(tags.length ? { tags } : {}),
      body: String(p.body ?? ''),
      state: p.draft === true ? 'draft' : 'queued',
      time_box: String(p.time_box ?? '2h'),
      clock: { length_s: 7200, default: p.time_box === undefined, start: null, end: null, overdue_since: null, told: 0, left_s: null },
      priority: (p.priority as 1 | 2 | 3 | undefined) ?? undefined,
      estimate: typeof p.estimate === 'number' ? p.estimate : null,
      parent: place.parent,
      blockers: blocker === null ? [] : [{ task: blocker, reason: '', at: this.now() }],
    });
    this.find(id).history![0].by = person;
    const made = this.find(id);
    this.emit(this.view(made));
    this.placed(made, place);
    return id;
  }

  /** Keeps node as the machine the task's session starts on (task.new's this_device). */
  place(id: number, node: string): void {
    this.change(this.find(id), { device: node });
  }

  /** Tells a task's change that is no change of its row, as a move's next stage. */
  touch(id: number): void {
    const t = this.find(id);
    this.emit(this.view(t));
  }

  /** The end of a task.move: its new machine and person, and the daemon's note of it on the task. */
  movedDevice(
    id: number,
    {
      device,
      runAs,
      note,
      seat,
      state,
    }: { device: string; runAs: string | undefined; note: string; seat?: { from: string; to: string }; state?: 'doing' },
  ): void {
    const t = this.find(id);
    if (note) this.addComment(t, { author: 'daemon', text: note });
    if (seat) (t.handoffLog ??= []).push({ at: this.now(), who: `${seat.from} → ${seat.to}`, text: note });
    // Why it waited was about the old machine.
    this.change(t, {
      device,
      run_as: runAs,
      hold_reason: null,
      held: undefined,
      ...(state && { state }),
      ...(seat && { to: seat.to, acting: seat.to, turns: [] }),
    });
  }

  edit(p: Record<string, unknown>, agent = false): void {
    const t = this.find(p.task);
    if (t.state === 'discarded' && Object.keys(p).some((k) => !['task', 'body', 'request_id'].includes(k)))
      throw new TaskFailure('refused', `task ${t.id} is closed`);
    if (p.evidence !== undefined && agent)
      throw new TaskFailure('refused', `only the founder can change the result of a done task; add a comment to ${t.id} instead`);
    if (p.evidence !== undefined && String(p.evidence).trim() === '')
      throw new TaskFailure('refused', `a done task keeps a result - an empty one would reopen ${t.id}`);
    if (p.evidence !== undefined && t.state !== 'done')
      throw new TaskFailure('refused', `task ${t.id} is not done - it has no result to edit yet`);
    if (p.owner !== undefined && !this.isAgent(String(p.owner))) throw new TaskFailure('bad_request', `no agent ${String(p.owner)}`);
    if (p.body !== undefined) this.images({ text: String(p.body), was: t.body, field: 'body', agent });
    const added = tagsOf(p.add_tags, 'add_tags');
    const removed = tagsOf(p.remove_tags, 'remove_tags');
    const waitOn = typeof p.blocked_by === 'number' ? this.find(p.blocked_by).id : null;
    const removeWait = typeof p.unblock === 'number' ? p.unblock : null;
    if (removeWait !== null && !t.blockers.some((b) => b.task === removeWait))
      throw new TaskFailure('refused', `task T${t.id} is not waiting on T${removeWait}`);
    const blockers = removeWait === null ? t.blockers : t.blockers.filter((b) => b.task !== removeWait);
    const parent = typeof p.parent === 'number' ? this.find(p.parent).id : p.no_parent === true ? null : undefined;
    if (waitOn !== null) this.refuseStoryWait(t.request, waitOn);
    if (typeof p.request === 'number') this.serveRequest(t, p.request);
    if (parent !== undefined) this.reparent(t, parent);
    const next = typeof parent === 'number' ? this.find(parent) : undefined;
    const movedStory = parent !== undefined && !!(this.storyOf(t) ?? this.storyOf(next));
    this.change(t, {
      ...(parent !== undefined ? { parent } : {}),
      ...(removeWait !== null || waitOn !== null
        ? {
            blockers:
              waitOn !== null && !blockers.some((b) => b.task === waitOn)
                ? [...blockers, { task: waitOn, reason: '', at: this.now() }]
                : blockers,
          }
        : {}),
      ...(typeof p.reporter === 'string' && { reporter: p.reporter }),
      ...(p.owner !== undefined ? { to: String(p.owner) } : {}),
      ...fieldsOf(p),
    });
    if (movedStory) {
      this.takeRequest(t, next?.request ?? null);
      this.movedUnder(this.storyOf(next));
    }
    this.retag(t, added, removed);
    if (waitOn !== null && this.blocks(waitOn)) this.takeBack(t.id, `waits on T${waitOn}: ${this.find(waitOn).title}`);
  }

  /** Tags added and removed on t, each a history row; one already there or not there is left as it is. */
  private retag(t: Row, added: string[], removed: string[]): void {
    const had = t.tags ?? [];
    const gone = removed.filter((x) => had.includes(x));
    const fresh = added.filter((x) => !had.includes(x));
    if (!gone.length && !fresh.length) return;
    t.tags = [...had.filter((x) => !gone.includes(x)), ...fresh].sort();
    const row = (was: string, now: string) => ({ at: this.now(), by: this.by, field: 'tag' as const, was, now });
    (t.history ??= []).push(...gone.map((x) => row(x, '')), ...fresh.map((x) => row('', x)));
  }

  /** As the daemon: the old parent stops waiting on t, and the new one waits on it as on a child named under it. */
  private reparent(t: Row, parent: number | null): void {
    if (parent === t.parent) throw new TaskFailure('refused', `task T${t.id} already sits there - nothing to move`);
    if (parent !== null && this.below(t.id, this.find(parent)))
      throw new TaskFailure('refused', `task T${t.id} cannot go under T${parent}: it is that task or sits above it`);
    const p = parent === null ? undefined : this.find(parent);
    if (p?.state === 'discarded') throw new TaskFailure('refused', `task T${p.id} is discarded - a task cannot go under it`);
    this.refuseDiscardedStory(p);
    const old = t.parent === null ? undefined : this.find(t.parent);
    if (old) this.change(old, { blockers: old.blockers.filter((b) => b.task !== t.id) });
    if (p) this.waitOnChild(p, t);
  }
}

// The task methods the fake serves; the rest (handoff) are refused as `unsupported`.
const SERVED = new Set([
  'tasks.list',
  'task.get',
  'task.comment.recipients',
  'task.seen',
  'warning.dismiss',
  'lessons.list',
  'settled.get',
  'lesson.remove',
  'access.list',
  'access.rule_remove',
  'task.history',
  'task.time',
  'task.changes',
  'task.file',
  'task.pr',
  'task.places',
  'task.move',
  'task.move_now',
  'task.move_cancel',
  'task.new',
  'task.edit',
  'task.discard',
  'task.ok',
  'task.redo',
  'task.done',
  'task.reopen',
  'task.queue',
  'task.draft',
  'task.release',
  'task.merge',
  'task.comment.add',
  'task.comment.edit',
  'task.comment.delete',
  'task.turn.pop',
]);
