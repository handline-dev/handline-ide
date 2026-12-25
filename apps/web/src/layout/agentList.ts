import { type Activity, activityOf, type AgentLike, restartingLine } from '@handline/app-core/shared';
import { onViewer, type Waited } from '#src/ui/waitWords.ts';

/** The sidebar's agents in the person's `order` (nav prefs); one not in it comes after, by name. */
export function ordered<A extends AgentLike>(agents: readonly A[], order: readonly string[] = []): A[] {
  const rank = (n: string) => {
    const i = order.indexOf(n);
    return i < 0 ? Infinity : i;
  };
  return [...agents].sort((x, y) => rank(x.key) - rank(y.key) || x.name.localeCompare(y.name));
}

// The handoffs that are restarts; one for a full context or a move has its own line in the chat.
const RESTARTS = new Set(['settings_applied', 'restart', 'chat_continued']);
/** Whether a restart is under way: from the setting's change until the new session is up. */
export const restarting = (a: Pick<AgentLike, 'handoff'>): boolean => !!a.handoff && RESTARTS.has(a.handoff.cause);

/** Why the agent's mark is not plain, in one line: a restart under way, else a start's status line, else the tasks it waits on, else the daemon's status line, else
 * its block's words; null while it works or rests. */
export function holdLine(a: Parameters<typeof activityOf>[0] & { needs_you?: { source?: string; title?: string } | null }): string | null {
  // A restart says so from the setting's change until the new session is up, while its mark shows it working.
  if (a.handoff && restarting(a)) return restartingLine(a.handoff);
  const act = activityOf(a);
  if (act === 'waking') return a.status?.text.trim() || null; // the daemon's own words: Starting in a moment, Starting
  if (act !== 'you' && act !== 'held' && act !== 'error') return null;
  const tasks = a.status?.reason === 'task' ? a.status.tasks : [];
  if (tasks.length) return `Waiting on ${tasks.map((t) => `T${t}`).join(', ')}`;
  const line = (a.needs_you?.source === 'daemon' ? a.needs_you.title?.trim() : '') || a.status?.text.trim();
  return line ? line[0].toUpperCase() + line.slice(1) : null;
}

/** The tasks a resting or asleep agent waits on (AgentView.waits_on), or null: it then shows the hourglass and that line, not a plain rest.
 * Without waits_on, a status that waits on tasks names them alone, under its current task: each row reads the rest from the task. */
export function waitsOf(
  a: Parameters<typeof activityOf>[0] & { waits_on?: { tasks?: Waited[] } | null; task?: { id: number } | null },
): Waited[] | null {
  const act = activityOf(a);
  if (act !== 'resting' && act !== 'asleep') return null;
  if (a.waits_on?.tasks) return a.waits_on.tasks;
  if (a.status?.reason !== 'task' || !a.status.tasks.length) return null;
  return a.status.tasks.map((task) => ({ task, state: 'queued', acting: null, for: a.task?.id ?? task, fromStatus: true }));
}

/** The agent's mark: a wait on `me`, for any of its tasks, is their turn; any other wait shows as rest. */
export const markActOf = (a: Parameters<typeof waitsOf>[0], me: string): Activity =>
  waitsOf(a)?.some((t) => onViewer(t, me)) ? 'you' : activityOf(a);

/** Splits the list for the sidebar: the pinned agents in pin order, and the rest as they stood. */
export function splitPinned<A extends AgentLike>(agents: readonly A[], pins: readonly string[]) {
  const pinned = agents.filter((a) => pins.includes(a.key)).sort((x, y) => pins.indexOf(x.key) - pins.indexOf(y.key));
  return { pinned, rest: agents.filter((a) => !pins.includes(a.key)) };
}
