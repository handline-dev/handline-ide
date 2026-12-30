// The founder's verdict on a story's sub-task that is Ready (TaskDetail.review): Approve hands it to the land_by agent it waited for,
// Send back returns it to its assignee with a note. The fake serves no agent's handoff, so a seed makes a task Ready.
import { Failure, invalidParams, settled } from '#src/errors.ts';
import { TaskFailure, type Row } from '#src/taskstore.ts';
import { TaskStories } from '#src/taskstory.ts';
import { agentOf } from '#src/tempview.ts';

type ReadyReview = NonNullable<Row['review']>;

export class TaskReviews extends TaskStories {
  private readonly readyFinishers = new WeakMap<ReadyReview, string>();

  seedReady(task: number, review: ReadyReview, finisher: string): void {
    this.find(task).review = review;
    this.readyFinishers.set(review, finisher);
  }

  private readonly takenBack = new WeakMap<ReadyReview, string>();

  /** As the daemon: the maker's pass with its why, or a new wait, takes a Ready back with no verdict. */
  takeBack(task: unknown, why: string): void {
    const t = this.find(task);
    if (!t.review?.ready) return;
    const review = { ...t.review, ready: false };
    this.takenBack.set(review, `${this.readyFinishers.get(t.review) ?? t.to} took T${t.id} back: ${why}`);
    this.change(t, { review });
    this.give(t);
  }

  private readonly answeredElsewhere = new Map<number, { device: string; by: string }>();

  /** Makes the next Approve or Send back of `task` find it already approved on `device` by `by`, as when another device answered first. */
  answerElsewhere(task: number, who: { device: string; by: string }): void {
    this.answeredElsewhere.set(task, who);
  }

  private readyTask(p: Record<string, unknown>, want: 'approved' | 'sent_back'): Row & { review: ReadyReview } {
    if (!Number.isInteger(p.task)) throw invalidParams('task is a task number', 'task');
    const t = this.find(p.task);
    const there = this.answeredElsewhere.get(t.id);
    if (there) throw settled({ outcome: 'approved', same: want === 'approved', ...there });
    if (t.review && !t.review.ready && t.decided)
      throw settled({ outcome: t.decided.verdict === 'approved' ? 'approved' : 'sent back', same: t.decided.verdict === want });
    const took = t.review && this.takenBack.get(t.review);
    if (took) throw new TaskFailure('refused', took);
    if (!t.review?.ready || t.state === 'done' || t.state === 'discarded')
      throw new TaskFailure(
        'refused',
        `T${t.id} is not Ready for you: only a story's sub-task its assignee finished waits for Approve or Send back`,
      );
    if (p.ready !== undefined && !(Number.isInteger(p.ready) && Number(p.ready) > 0))
      throw invalidParams('ready is a comment number', 'ready');
    if (p.ready !== undefined && p.ready !== t.review.comment) throw new TaskFailure('refused', 'a newer result came: look again');
    return t as Row & { review: ReadyReview };
  }

  ok(p: Record<string, unknown>, person: string): string {
    if (p.note != null && typeof p.note !== 'string') throw invalidParams('note is text', 'note');
    const t = this.readyTask(p, 'approved');
    const to = t.review.land_by;
    const note = p.note?.trim() ?? '';
    let answerComment: number | undefined;
    if (note) {
      this.images({ text: note, was: '', field: 'note', agent: false });
      const finisher = agentOf(this.host.sessions, t.turns?.at(-1)?.by ?? t.to);
      const comment = this.addComment(t, { author: person, text: note });
      answerComment = comment.id;
      const body = `T${t.id} approved by <@${person}> (comment ${comment.id}): ${note}`;
      const request = this.host.script.boardSay(finisher, body);
      comment.readers = [{ agent: finisher, request, state: 'read', at: comment.at }];
    }
    const handoffLog = [...(t.handoffLog ?? []), { at: this.now(), who: `human → ${to}`, text: 'Approved (the founder).' }];
    const turnLog = [...(t.turnLog ?? []), { at: this.now(), who: `human → ${t.to}`, text: '', turn: 'pop' as const }];
    const decided = { at: this.now(), ...this.readyAsk(t), answerComment, verdict: 'approved' as const };
    this.change(t, {
      turns: t.turns?.slice(0, -1),
      acting: to,
      to,
      handoffLog,
      turnLog,
      decided,
      review: { ...t.review, ready: false, ok: true },
    });
    return `T${t.id} is approved: handed to ${to} to merge`;
  }

  redo(p: Record<string, unknown>, person: string): { said: string; comment: number } {
    if (p.note != null && typeof p.note !== 'string') throw invalidParams('note is text', 'note');
    if (p.images != null && !(Array.isArray(p.images) && p.images.length <= 8 && p.images.every((id) => /^[0-9a-f]{16}$/.test(String(id)))))
      throw invalidParams('images are up to 8 attachment ids', 'images');
    const t = this.readyTask(p, 'sent_back');
    const pick = typeof p.to === 'string' && p.to && p.to !== t.to ? p.to : undefined;
    if (pick === t.review.land_by) throw new TaskFailure('refused', `T${t.id}: Approve hands it to ${pick}`);
    if (pick && /^p[1-9]\d*$/.test(pick)) throw invalidParams('to is an agent', 'to'); // a person key, as actor.IsPerson reads it
    if (pick && !this.isAgent(pick)) throw new Failure('not_found', `no agent named ${pick}`, { what: 'agent', name: pick });
    const redo = t.review.redo + 1;
    const ask = this.readyAsk(t);
    this.change(t, { review: { ...t.review, ready: false, redo } });
    // The comment passes the turn back. Publish it as a verdict after the turn is off.
    const comment = this.comment({
      p: {
        task: t.id,
        text:
          [(p.note as string | undefined)?.trim() ?? '', ...((p.images as string[] | undefined) ?? []).map((id) => `![](attachment:${id})`)]
            .filter(Boolean)
            .join('\n') || 'Sent back without a reason.',
      },
      op: 'add',
      person,
      recordDecision: false,
    });
    const decided = { at: this.now(), ...ask, answerComment: comment, verdict: 'sent_back' as const };
    this.change(t, { decided, ...(pick && { to: pick, acting: pick }) });
    if (!pick) return { said: `T${t.id} sent back to ${t.to} (${redo}×)`, comment };
    return { said: `T${t.id} sent back (${redo}×) and given to ${pick}`, comment };
  }

  private readyAsk(t: Row & { review: ReadyReview }): { askComment: number; asked_by?: string } {
    const askComment = t.review.comment;
    const asked_by = this.readyFinishers.get(t.review) ?? t.comments?.find((entry) => entry.id === askComment)?.author;
    return { askComment, asked_by };
  }
}
