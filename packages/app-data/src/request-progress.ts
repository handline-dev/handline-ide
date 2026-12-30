// The requests in progress in the words and marks both apps show. The daemon decides each one's state; nothing here works one out.
import type { InProgressRequest, RequestStoppedWork } from '@handline/client';

/** `later`, `queued` and `doing` are drawn as a task's states of those names are. */
export type ProgressMark = 'later' | 'queued' | 'doing' | 'stopped' | 'paused';
type NameOf = (agent: string) => string;

// Top to bottom: what matters most is next to Your turn, below the list.
const ORDER: ProgressMark[] = ['later', 'queued', 'doing', 'paused', 'stopped'];

/** The stop a row names: a real one before a pause, which is the person's own choice. */
const namedStop = (r: InProgressRequest) => r.stopped.find((w) => w.reason !== 'paused') ?? r.stopped.at(0);
const markOfStop = (w: RequestStoppedWork | undefined): ProgressMark => (w?.reason === 'paused' ? 'paused' : 'stopped');

/** The mark of a request; null for one that waits on the person, which is their own turn. */
export function progressMark(r: InProgressRequest): ProgressMark | null {
  if (r.later) return 'later';
  if (r.state === 'your_turn') return null;
  if (r.state === 'running') return 'doing';
  return r.state === 'stopped' ? markOfStop(namedStop(r)) : 'queued';
}

/** The rows of In progress in their order; one that waits on the person is listed under Your turn only. */
export const requestsInProgress = (list: readonly InProgressRequest[]): InProgressRequest[] =>
  ORDER.flatMap((mark) => list.filter((r) => progressMark(r) === mark));

function stopReason(w: RequestStoppedWork, nameOf: NameOf): string {
  const who = nameOf(w.agent);
  return {
    usage_limit: `${who} is at a usage limit`,
    device_offline: `${who}'s device is offline`,
    stopped: `${who} stopped`,
    paused: `${who} paused`,
  }[w.reason];
}

function workingOnIt(r: InProgressRequest, nameOf: NameOf): string {
  const [first, second, ...rest] = [...new Set(r.running.map((w) => w.agent))].map(nameOf);
  if (!second) return `${first} is working on it`;
  return `${first} and ${rest.length ? `${rest.length + 1} more` : second} are working on it`; // copy-ok: the agreed words
}

/** What the next task stands behind: "after lander's other work"; null with nothing ahead. */
function behind(r: InProgressRequest, nameOf: NameOf): string | null {
  const next = r.next;
  if (!next?.agent || !next.behind) return null;
  return `after ${nameOf(next.agent)}'s ${next.behind === 'other_work' ? 'other work' : 'work'}`;
}

/** A row's second line: `text`, then `stop`, in red when `red`. */
export function progressLine(r: InProgressRequest, nameOf: NameOf): { text: string; stop: { text: string; red: boolean } | null } {
  if (r.later) return { text: 'Later', stop: null };
  const named = namedStop(r);
  const stop = named ? { text: stopReason(named, nameOf), red: named.reason !== 'paused' } : null;
  if (r.state === 'running') return { text: workingOnIt(r, nameOf), stop };
  if (r.state === 'stopped') return { text: '', stop };
  const after = behind(r, nameOf);
  return { text: after ? `Up next · ${after}` : 'Up next', stop };
}

/** A task an opened request names under its title, `note` being its agent or why it does not move. */
export interface ProgressWork {
  task: number;
  title: string;
  mark: ProgressMark;
  note: string;
  red: boolean;
}

/** The running tasks of an opened request and the stopped ones, else the one first in line. */
export function progressWork(r: InProgressRequest, nameOf: NameOf): ProgressWork[] {
  const work: ProgressWork[] = [
    ...r.running.map(({ task, title, agent }) => ({ task, title, mark: 'doing' as const, note: nameOf(agent), red: false })),
    ...r.stopped.map((w) => ({
      task: w.task,
      title: w.title,
      mark: markOfStop(w),
      note: stopReason(w, nameOf),
      red: w.reason !== 'paused',
    })),
  ];
  if (work.length || !r.next) return work;
  const after = behind(r, nameOf) ?? 'up next';
  return [{ task: r.next.task, title: r.next.title, mark: 'queued', note: after[0].toUpperCase() + after.slice(1), red: false }];
}
