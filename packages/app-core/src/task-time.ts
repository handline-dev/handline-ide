// Where a task's time went as the screen draws it: task.time's segments in order, and the seconds each kind took.
import type { TaskClock, TimeSegment } from '@handline/client';

export type TimeKind = TimeSegment['kind'];

/** What a stretch is, in the person's words: a waiting stretch is told by what it waits on. */
export type TimeLabel = 'working' | 'founder' | 'task' | 'agent' | 'account' | 'waiting' | 'queued' | 'starting';

/** The labels in the order the totals list them. */
export const TIME_LABELS: readonly TimeLabel[] = ['working', 'founder', 'task', 'agent', 'account', 'waiting', 'queued', 'starting'];

const WORD: Record<TimeLabel, string> = {
  working: 'Doing',
  founder: 'Your turn',
  task: 'Waiting on a task',
  agent: 'Waiting on an agent',
  account: 'At a usage limit',
  waiting: 'Waiting',
  queued: 'Waiting to start',
  starting: 'Starting',
};

/** Only a wait on a task or an agent keeps the daemon's line, because it names which; every other stretch says its own word. */
const named = (s: Pick<TimeSegment, 'kind' | 'on'>): boolean => s.kind === 'waiting' && (s.on === 'task' || s.on === 'agent');

export const labelOf = (s: Pick<TimeSegment, 'kind' | 'on'>): TimeLabel => (s.kind === 'waiting' ? (s.on ?? 'waiting') : s.kind);

export interface TimeRow {
  kind: TimeKind;
  label: TimeLabel;
  /** The stretch's word, or for a wait on a task or an agent the daemon's line naming it. */
  text: string;
  from: string;
  to: string;
  seconds: number;
  /** The share of the whole, 0 to 1. */
  share: number;
}
export interface TimeTotal {
  label: TimeLabel;
  word: string;
  seconds: number;
}
export interface TimeView {
  rows: TimeRow[];
  /** Only the kinds the task spent time in. */
  totals: TimeTotal[];
  /** The sum of the segments. */
  seconds: number;
}

/** The segments in order of time, with each one's share of the whole and the total per kind. */
export function timeView(segments: TimeSegment[]): TimeView {
  const sorted = [...segments].sort((a, b) => a.from.localeCompare(b.from));
  const seconds = sorted.reduce((n, s) => n + s.seconds, 0);
  const rows = sorted.map((s) => ({
    kind: s.kind,
    label: labelOf(s),
    text: named(s) && s.text ? s.text : WORD[labelOf(s)].toLowerCase(),
    from: s.from,
    to: s.to,
    seconds: s.seconds,
    share: seconds ? s.seconds / seconds : 0,
  }));
  const totals = TIME_LABELS.map((label) => ({
    label,
    word: WORD[label],
    seconds: sorted.filter((s) => labelOf(s) === label).reduce((n, s) => n + s.seconds, 0),
  })).filter((t) => t.seconds > 0);
  return { rows, totals, seconds };
}

/** What is left of a task's time box at `now`, in seconds (below zero once over), and the box's length. While the clock runs it ends at
 * `end`; paused, `left_s` holds what it had left. */
export function timeLeft(c: Pick<TaskClock, 'left_s' | 'end' | 'length_s'>, now: number): { left: number; total: number } {
  return { left: c.left_s ?? (c.end ? (Date.parse(c.end) - now) / 1000 : c.length_s), total: c.length_s };
}
