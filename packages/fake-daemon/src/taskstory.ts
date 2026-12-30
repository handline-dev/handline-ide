// A request story, as the daemon keeps it: a new request's own task, under which the work for the request opens. Work placed there
// holds the story only through a recorded wait, and a done while given work is open ends the story's own part until that work ends.
// A request seeded without `ownPart` is an old one and behaves as before.
import { TaskVerbs } from '#src/taskverbs.ts';
import { TaskFailure, type Row } from '#src/taskstore.ts';

/** Where task.new puts a task: its parent, the request it serves, and the parent that waits on it when the caller named one. */
export type Placement = { parent: number | null; request: number | null; holds?: Row; story?: boolean };

const given = (t: Row) => t.state === 'queued' || t.state === 'doing';

export class TaskStories extends TaskVerbs {
  placement(p: Record<string, unknown>, person: string, agent: boolean): Placement {
    if (typeof p.parent === 'number') {
      if (p.request !== undefined) throw new TaskFailure('bad_request', 'request goes with no parent');
      const holds = this.find(p.parent);
      this.refuseDiscardedStory(holds);
      return { parent: holds.id, request: holds.request ?? null, holds };
    }
    if (typeof p.request === 'number') {
      const root = this.requestOf(p.request);
      if (!root.ownPart) return { parent: null, request: root.id };
      this.refuseDiscardedStory(root);
      return { parent: root.id, request: root.id };
    }
    if (!agent) return { parent: null, request: null, story: true };
    const held = this.host.sessions.get(person)?.fx.task?.id;
    const story = p.no_parent === true ? undefined : this.all().find((r) => r.id === held && this.inHand(r));
    return story ? { parent: story.id, request: story.id } : { parent: null, request: null };
  }

  /** Whether a story is its agent's to open work under: open, and either still on its own part or back from the given work. */
  private inHand(t: Row): boolean {
    return !!t.ownPart && given(t) && (t.ownPart === 'open' || !t.blockers.some((b) => this.blocks(b.task)));
  }

  /** After a new task's row is made: the wait its named parent has on it, and the stories above it. */
  protected placed(t: Row, { holds }: Placement): void {
    if (holds) this.waitOnChild(holds, t);
    this.syncUp(t.parent);
  }

  /** An open parent waits on an open child named under it; a story not on a draft, and one whose own part is done syncs its waits. */
  protected waitOnChild(parent: Row, child: Row): void {
    if (!this.open(parent.id) || !this.open(child.id) || parent.ownPart === 'done') return;
    if ((parent.ownPart && child.state === 'draft') || parent.blockers.some((b) => b.task === child.id)) return;
    this.change(parent, { blockers: [...parent.blockers, { task: child.id, reason: '', at: this.now() }] });
  }

  private requestOf(task: unknown): Row {
    const t = this.find(task);
    if (t.request === undefined || t.request === null) throw new TaskFailure('refused', `task T${t.id} serves no founder request`);
    return this.find(t.request);
  }

  /** The story a task serves, when its request is a new one. */
  protected storyOf(t: Row | undefined): Row | undefined {
    return this.all().find((r) => r.id === t?.request && r.ownPart);
  }

  protected refuseDiscardedStory(at: Row | undefined): void {
    for (const t of this.upFrom(at?.id))
      if (t.ownPart && t.state === 'discarded') throw new TaskFailure('refused', `task T${t.id} is discarded: it cannot take new work`);
  }

  /** A task of the same request cannot wait on a story whose own part is done: it is waiting for work like this one. */
  protected refuseStoryWait(request: number | null | undefined, on: number): void {
    const story = this.find(on);
    if (story.ownPart === 'done' && this.open(on) && request === on)
      throw new TaskFailure('refused', `task T${on} has finished its own part: wait on the work under it instead`);
  }

  /** A move under a new story: its request's waits on a story whose own part is done go, as at that finish. */
  protected movedUnder(story: Row | undefined): void {
    if (story?.ownPart === 'done') this.releaseSameRequest(story);
  }

  /** Drops the waits on a story held by tasks of its own request. */
  private releaseSameRequest(story: Row): void {
    for (const t of this.all())
      if (t.request === story.id && t.blockers.some((b) => b.task === story.id))
        this.change(t, { blockers: t.blockers.filter((b) => b.task !== story.id) });
  }

  /** task.edit's request: a task with no parent serves that request, under its story when it is a new one. */
  protected serveRequest(t: Row, of: unknown): void {
    const root = this.requestOf(of);
    if (t.parent !== null) throw new TaskFailure('refused', `task T${t.id} is a sub-task: it serves its parent's request`);
    if (t.request === t.id && this.all().some((r) => r !== t && r.request === t.id))
      throw new TaskFailure('refused', `other tasks serve T${t.id} as their request`);
    if (this.all().some((r) => r.parent === t.id))
      throw new TaskFailure('refused', `task T${t.id} has sub-tasks, which serve its request: set it on a task with none`);
    if (root === t) return;
    if (root.ownPart) this.refuseDiscardedStory(root);
    delete t.ownPart;
    t.my_request = false;
    this.takeRequest(t, root.id, { moved: true });
    if (root.ownPart) {
      this.change(t, { parent: root.id });
      this.movedUnder(root);
    }
  }

  /** A moved task and all below it serve `request`; a request root below it keeps its own. */
  protected takeRequest(t: Row, request: number | null, { moved = false } = {}): void {
    if (!moved && t.request === t.id) return;
    t.request = request;
    this.emit(this.view(t));
    for (const child of this.all()) if (child.parent === t.id) this.takeRequest(child, request);
  }

  /** The first open given task on each branch below t. */
  private givenBelow(t: Row): number[] {
    return this.all()
      .filter((r) => r.parent === t.id)
      .flatMap((r) => (given(r) ? [r.id] : this.givenBelow(r)));
  }

  /** A story whose own part is done waits on exactly its open given work, and is open again while there is some. */
  private sync(story: Row): void {
    if (story.ownPart !== 'done' || story.state === 'discarded') return;
    const on = this.givenBelow(story);
    const kept = story.blockers.filter((b) => {
      const r = this.all().find((x) => x.id === b.task);
      return !r || !this.below(story.id, r) || on.includes(b.task);
    });
    const added = on.filter((id) => !kept.some((b) => b.task === id)).map((task) => ({ task, reason: '', at: this.now() }));
    const reopen = on.length > 0 && story.state === 'done';
    if (!reopen && !added.length && kept.length === story.blockers.length) return;
    if (reopen) this.archiveResult(story);
    this.change(story, { blockers: [...kept, ...added], ...(reopen && { state: 'queued', done: null, evidence: null }) });
  }

  /** The task and each one above it, nearest first. */
  private *upFrom(id: number | null | undefined): Generator<Row> {
    const t = this.all().find((r) => r.id === id);
    if (!t) return;
    yield t;
    yield* this.upFrom(t.parent);
  }

  private syncUp(parent: number | null | undefined): void {
    for (const t of this.upFrom(parent)) this.sync(t);
  }

  protected override change(task: Row, patch: Partial<Row>): void {
    const was = task.parent;
    super.change(task, patch);
    if (!('state' in patch) && !('parent' in patch)) return;
    this.syncUp(task.parent);
    if (was === task.parent) return;
    this.detach(was, task.id);
    this.syncUp(was);
  }

  /** A finished story above the old place stops waiting on what moved out from under it. */
  private detach(from: number | null | undefined, moved: number): void {
    for (const story of this.upFrom(from)) {
      if (story.ownPart !== 'done') continue;
      const stays = story.blockers.filter((b) => !this.below(moved, this.find(b.task)));
      if (stays.length < story.blockers.length) this.change(story, { blockers: stays });
    }
  }

  /** A discarded story's open children leave it for its own place, keeping their request. */
  override discardMany(items: { task: unknown; reason: unknown }[]): void {
    super.discardMany(items);
    for (const { task } of items) {
      const story = this.find(task);
      if (!story.ownPart) continue;
      for (const child of this.all().filter((r) => r.parent === story.id && this.open(r.id))) this.change(child, { parent: story.parent });
    }
  }

  override done(p: Record<string, unknown>, by: { agent: boolean; person: string } = { agent: false, person: 'human' }): string {
    const t = this.find(p.task);
    if (!t.ownPart || !given(t)) return super.done(p);
    const open = this.givenBelow(t);
    const list = (ids: number[]) => ids.map((id) => `T${id}`).join(', ');
    // a person is held by the given work only; an agent by its waits too, and by given work once its own part is done
    if (open.length && (!by.agent || t.ownPart === 'done'))
      throw new TaskFailure('refused', `task T${t.id} has given work open: ${list(open)}`);
    const waits = t.blockers.filter((b) => this.blocks(b.task)).map((b) => b.task);
    if (waits.length && by.agent) throw new TaskFailure('refused', `task T${t.id} waits on ${list(waits)}`);
    t.ownPart = 'done';
    this.releaseSameRequest(t);
    if (!open.length) return super.done(p);
    this.addComment(t, { author: by.person, text: String(p.evidence ?? '') || 'Done' });
    this.change(t, { state: 'queued', turns: [], acting: t.to });
    this.sync(t);
    this.host.inbox.closeAsks(t.id);
    return `task T${t.id}'s own part is done; it waits for its given work`;
  }

  override reopen(p: Record<string, unknown>): void {
    const t = this.find(p.task);
    this.refuseDiscardedStory(this.all().find((r) => r.id === t.parent));
    super.reopen(p);
    if (!t.ownPart) return;
    t.ownPart = 'open';
    this.change(t, { blockers: t.blockers.filter((b) => this.open(b.task) || !this.below(t.id, this.find(b.task))) });
  }

  override move(p: Record<string, unknown>, from: readonly string[], to: 'draft' | 'queued'): void {
    if (to === 'queued') for (const id of (p.tasks as number[]) ?? []) this.refuseDiscardedStory(this.find(id));
    super.move(p, from, to);
  }
}
