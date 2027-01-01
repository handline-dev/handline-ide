import { tellFailedRows, wasSaid, type WriteMethod } from '@handline/app-data';
import type { Store } from '@handline/app-core/shared';
import { toast } from '#src/ui/toast.tsx';

/** Rows written together (`inline`) failed: the store's one notice for those that may pass, then one line of the screen's for the rest
 *  (refused, or a lost connection, which the store does not say). */
export function sayFailedRows<F extends { why: unknown }>(
  store: Store,
  method: WriteMethod,
  { failed, again, line }: { failed: F[]; again: (rows: F[]) => void; line: (rest: [F, ...F[]]) => string },
) {
  tellFailedRows(store, method, { failed, again });
  const [first, ...more] = failed.filter((f) => !wasSaid(f.why));
  if (first) toast(line([first, ...more]), { tone: 'warning' });
}
