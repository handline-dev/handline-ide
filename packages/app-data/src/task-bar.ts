// What holds a task on its own page, said as the bar in its agent's chat says it: the cause in one line, and what gets past it.
import { startFailed } from '@handline/app-core/agents';
import { limitLine } from '@handline/app-core/usage';
import { clockOrDay } from '@handline/app-core/shared';
import { heldBy, startWords } from '@handline/app-core/tasks';
import type { TaskDetail } from '@handline/client';
import { useHoldNames } from '#src/hold-names.ts';
import { useAccounts, useDirectory, useRead } from '#src/read.ts';
import { useSend, useSentTask, useTaskPlace } from '#src/task-place.ts';

type TaskBar = {
  /** `failed`: it was sent to a device and did not start there. */
  kind: NonNullable<ReturnType<typeof heldBy>>['kind'] | 'failed';
  says: string;
  reason: string | null;
  /** When an account at its limit resets, for a screen that has room to say it. */
  resets?: string | null;
  /** Start it on a device, start its agent where it is, move it off its device, give its agent another account, or look at the accounts;
   *  null where nothing but time gets past it. */
  act: 'start' | 'force' | 'device' | 'account' | 'accounts' | null;
};

/** The bar of `t`, and the task it waits behind; a move of it, or a send under way, is told in the bar's place. */
export function useTaskBar(t: TaskDetail | undefined): { bar: TaskBar | null; behind: number | null } {
  const at = useTaskPlace(t);
  const dir = useDirectory();
  const sentTask = useSentTask(t);
  const send = useSend(sentTask);
  const names = useHoldNames();
  const accounts = useAccounts().data?.accounts;
  // Helpers too, which useAgents leaves out.
  const agent = useRead('agents.list', {}).data?.agents.find((a) => a.key === (t?.acting ?? t?.to));
  const open = t?.state === 'queued' || t?.state === 'doing';
  const places = useRead('task.places', { task: t?.id ?? 0 }, { enabled: open && !!agent, refetchMs: 10_000 }).data;
  const none = { bar: null, behind: null };
  // What its device or its login holds is no move.
  const state = at?.place.state?.kind;
  const failed = send?.failed ? send : null;
  const moves = !!state && state !== 'offline' && state !== 'login' && state !== 'unstarted';
  if (!t || !open || moves || (send && !failed)) return none;
  const barOf = (bar: Omit<TaskBar, 'reason'>, reason: string | null = null) => ({ bar: { ...bar, reason }, behind: null });
  if (!failed && at?.place.held?.kind === 'offline')
    return barOf({ kind: 'offline', says: `${at.place.device} is offline`, act: at.place.canMove ? 'device' : null });
  const waits = t.state === 'queued';
  // A begun task has its cause among its places only; a queued one's comes with the task, as it changes.
  const cause = waits ? t.waiting?.cause : places?.wait_cause;
  const by = heldBy(cause, names);
  // Another start fails the same way while its account is at the limit or its device offline: those say more than the failure.
  if (failed && by?.kind !== 'limit' && by?.kind !== 'offline') {
    const { says, reason } = startFailed({ device: failed.device, why: startWords(dir, failed.why) });
    return barOf({ kind: 'failed', says, act: 'start' }, reason);
  }
  if (!by) return { bar: null, behind: (cause?.kind === 'behind_task' && cause.task) || null };
  if (by.kind !== 'limit') return barOf({ ...by, act: waits ? 'start' : by.kind === 'busy' ? 'force' : null });
  const wait = agent?.limit_wait;
  const until = cause?.kind === 'usage_wall' ? cause.until : null;
  if (!wait) return barOf({ ...by, resets: until ? `resets ${clockOrDay(until)}` : null, act: agent ? 'account' : null });
  const vendorOf = (name: string) => accounts?.find((a) => a.name === name)?.vendor;
  const { subject, reason, action } = limitLine(wait, { account: names.account, vendorOf, clock: clockOrDay });
  return barOf({ ...by, says: subject, resets: reason, act: action === 'accounts' ? action : action && 'account' });
}
