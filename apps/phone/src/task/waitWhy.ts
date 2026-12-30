// Why a task waits, in the daemon's words as a person reads them: cut to the cause, its agents by name.
import { plainRefs, type Directory } from '@handline/app-core/shared';
import { waitCause } from '@handline/app-core/tasks';
import type { Task } from '@handline/client';

export function waitWhy(dir: Directory, t: Pick<Task, 'waiting' | 'block_reason' | 'hold_reason'>): string | null {
  const why = t.waiting?.text ?? t.block_reason ?? t.hold_reason;
  return why ? plainRefs(dir, waitCause(why)) : null;
}
