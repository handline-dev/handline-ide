import type { Comment, HistoryRow, LineAnswer, Task, TaskClock, TaskDetail, TaskPR, TaskWaiting, TimeSegment } from '@handline/contract';
import type { SeedCommit } from '#src/taskchanges.ts';
import { OWNER } from '#src/names.ts';

type Verdict = NonNullable<NonNullable<Task['decided']>['verdict']>;

export type Row = Omit<Task, 'decided'> & {
  body: string;
  comments?: Comment[];
  decided?:
    | Task['decided']
    | {
        at: string;
        verdict: Verdict;
        askComment: number;
        asked_by?: string;
        answerComment?: number;
      };
  notes?: { at: string; who: string; text: string }[]; // the notes it was sent back with
  turnLog?: { at: string; who: string; text: string; turn: 'push' | 'pop'; comment?: number }[]; // turns pushed (`by → to`, the ask) and given back (`from → to`)
  turnFrom?: string; // the time the founder's turn on top is dated from
  asked?: number[]; // the comments each turn to the founder was given or moved to, kept after the turn is gone (the daemon's turn events)
  handoffLog?: { at: string; who: string; text: string }[]; // handoffs (`from → to`, the note)
  blockers: { task: number; reason: string; at?: string }[];
  reporter?: string;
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
  /** The release notes of its commits (TaskDetail.release_notes); a seed sets them. */
  releaseNotes?: TaskDetail['release_notes'];
  /** What the task and its sub-tasks cost (TaskDetail.spend); a seed sets it. Only task.get serves it: a list row and a change notice carry none. */
  spend?: TaskDetail['spend'];
  /** Its pull request as GitHub has it (task.pr); a seed sets it. Without it a task that names one reads as gh logged out. */
  pull?: TaskPR;
  /** Its done lines, and the lines of its parent it covers; a seed sets them. */
  lines?: { n: number; text: string }[];
  covers?: number[];
  /** The parent's lines its newest finish answered (TaskDetail.answers); a seed sets them. */
  answers?: LineAnswer[];
  /** The node id its session starts on, kept once; task.get serves it, null until placed. */
  device?: string | null;
  /** A new request's own task, a story (taskstory.ts): whether its own part is still to do. Unset on every other task. */
  ownPart?: 'open' | 'done';
  /** Whose account runs it on that machine, when not its holder's owner: runs_on's person. */
  run_as?: string;
  /** Why the daemon holds it (Task.waiting while queued, else only task.places), with the typed cause; a seed sets it, and a move drops it. */
  held?: Pick<TaskWaiting, 'on' | 'text' | 'cause'>;
};

/** The person a request opened by `from` is from; null for an agent's, whose row names the person itself (requested_by). */
const personKey = (from: string) => (from === 'human' ? OWNER : /^p\d+$/.test(from) ? from : null); // human: an alias of the person's key

export function taskFields(row: Row): Task {
  const {
    body: _b,
    comments: _m,
    notes: _n,
    blockers: _blockers,
    reporter: _reporter,
    clock: _clock,
    estimate: _e,
    todo: _todo,
    spend,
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
    releaseNotes: _releaseNotes,
    lines: _lines,
    covers: _covers,
    answers: _answers,
    device: _device,
    run_as: _runAs,
    ownPart: _ownPart,
    held: _held,
    decided,
    ...t
  } = row;
  return {
    ...t,
    ...('decided' in row && { decided: decisionOf(decided, row.comments) }),
    spent_usd: spend?.usd ?? null,
    requested_by: t.my_request ? (t.requested_by ?? personKey(t.from)) : null,
  };
}

function decisionOf(decided: Row['decided'], comments: Row['comments']): Task['decided'] {
  if (!decided || !('askComment' in decided)) return decided;
  const textOf = (id?: number) => comments?.find((comment) => comment.id === id)?.text ?? '';
  return {
    at: decided.at,
    verdict: decided.verdict,
    ask: textOf(decided.askComment),
    ...(decided.asked_by !== undefined && { asked_by: decided.asked_by }),
    answer: textOf(decided.answerComment),
  };
}
