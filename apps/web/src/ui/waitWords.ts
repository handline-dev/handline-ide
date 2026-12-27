// What an agent's waited tasks (AgentView.waits_on.tasks) say in its line: what the viewer must do first, then who else acts.
import type { AgentView } from '@handline/client';
import { isPersonKey } from '@handline/app-core/shared';
import { STATE } from '#src/ui/taskLook.tsx';

/** A task the agent waits on; `fromStatus` when only its status named it, so its state and who come from the task's own read. */
export type Waited = NonNullable<NonNullable<AgentView['waits_on']>['tasks']>[number] & { fromStatus?: true };

/** Whether `t` waits on the viewer: they act on it, or an ask to the owner is open on a task an agent acts on; not while they put it off. */
export const onViewer = (t: Waited, me: string): boolean =>
  !t.later && (t.acting === me || (t.state === 'waiting' && !isPersonKey(t.acting)));

const BLOCKED = STATE.blocked.word;

/** Its state's word for the viewer, as look() has it: their own is Your turn, another person's turn is Waiting on. */
export const wordOf = (t: Waited, me: string): string => {
  if (t.state === 'draft') return STATE.draft.word;
  if (onViewer(t, me)) return STATE.waiting.word;
  return t.state === 'waiting' ? BLOCKED : STATE[t.state].word;
};

/** `items` under each `key`, in the order first met. */
export function groupBy<T, K>(items: readonly T[], key: (item: T) => K): Map<K, T[]> {
  const out = new Map<K, T[]>();
  for (const x of items) out.set(key(x), [...(out.get(key(x)) ?? []), x]);
  return out;
}

/** A waited task as its line and rows show it: `title` and its open blockers once read. */
export type Shown = Waited & { title?: string; blockedBy?: readonly number[] };

/** The order the line and rows name them in: on the viewer, then one being worked on, then any other, then one the viewer put off,
 * and last one `agent` holds itself. A draft waiting on another listed draft goes after it, so the first draft named can start. */
export function waitOrder(tasks: readonly Shown[], me: string, agent: string): Shown[] {
  const drafts = new Set(tasks.filter((t) => t.state === 'draft').map((t) => t.task));
  const waits = (t: Shown) => (t.state === 'draft' && t.blockedBy?.some((b) => b !== t.task && drafts.has(b)) ? 0.1 : 0);
  const rank = (t: Shown) => (onViewer(t, me) ? 0 : t.acting === agent ? 3 : t.later ? 2.5 : t.state === 'doing' ? 1 : 2) + waits(t);
  return [...tasks].sort((x, y) => rank(x) - rank(y));
}

/** The first clause of why a task waits, as a request's row says it ("Waiting on T<n>"); null when the daemon gives no reason. */
export function waitingLine(t: { waiting?: { text?: string | null } | null; block_reason?: string | null; hold_reason?: string | null }) {
  const why = t.waiting?.text ?? t.block_reason ?? t.hold_reason;
  return (
    why
      ?.split(/[,;(]/)[0]
      .trim()
      .replace(/^blocked by\b/i, 'Waiting on') ?? null
  );
}

/** The tasks a waiting line names ("Waiting on T<n>, T<m>"), in order; empty when it names none. */
export const waitedIds = (line: string | null): number[] =>
  line?.startsWith('Waiting on') ? [...line.matchAll(/\bT(\d+)\b/g)].map((m) => Number(m[1])) : [];
