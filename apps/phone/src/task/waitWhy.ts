// Why a task waits, in the daemon's words as a person reads them: its agents by name, without the "waiting:" that says it twice.
import { plainRefs, type Directory } from '@handline/app-core/shared';
import type { Task } from '@handline/client';

export function waitWhy(dir: Directory, t: Pick<Task, 'waiting' | 'block_reason' | 'hold_reason'>): string | null {
  const why = t.waiting?.text ?? t.block_reason ?? t.hold_reason;
  return why ? plainRefs(dir, why.replace(/^waiting: /, '')) : null;
}
