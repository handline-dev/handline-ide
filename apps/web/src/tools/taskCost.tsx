// What a task cost: its amount, and when it runs far above its assignee's usual, the amount in red with the usual and the holder's why.
import { TriangleAlert } from 'lucide-react';
import { APP_LOCALE } from '@handline/app-core/shared';
import type { Task } from '@handline/client';

export const usd = (n: number) => `$${n < 100 ? n.toFixed(2) : Math.round(n).toLocaleString(APP_LOCALE)}`;

/** Far above its usual: its own line under the task's. Null otherwise; the amount then rides in the task's detail line. */
export function CostAbove({ t }: { t: Task }) {
  if (!t.above || t.spent_usd == null) return null;
  return (
    <div className="flex min-w-0 items-center gap-2 text-xs">
      <span className="flex shrink-0 items-center gap-1 font-medium text-danger">
        <TriangleAlert size={12} aria-label="Far above usual" />
        {usd(t.spent_usd)}
      </span>
      {t.usual_usd != null && <span className="shrink-0 text-muted">usual {usd(t.usual_usd)}</span>}
      {t.cost_reason && (
        <span className="min-w-0 truncate text-fg">
          <b>Why:</b> {t.cost_reason}
        </span>
      )}
    </div>
  );
}
