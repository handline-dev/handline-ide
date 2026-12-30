/* eslint-disable handline/copy -- the agreed words, which the design writes as sentences */
// The main computer's page while Handline is slow: since when, how slow and why. It goes when the slow spell ends.
import { clockOrDay } from '@handline/app-core/shared';
import { useRead } from '@handline/app-data';
import { Snail } from 'lucide-react';
import { slowCause } from '#src/requests/warnings.ts';
import { Appearing } from '#src/ui/Grow.tsx';

export function SlowCard() {
  const need = useRead('daemon.status', {}).data?.needs_you?.find((n) => n.kind === 'slow');
  return (
    <Appearing gap={6}>
      {need?.slow && (
        <div className="flex items-center gap-3 rounded-xl border border-border bg-bg px-4 py-2 text-sm">
          <Snail size={14} className="shrink-0 text-warning-text" />
          <span className="flex min-w-0 flex-1 flex-col">
            <span>Handline has been slow since {clockOrDay(need.since)}</span>
            <span className="text-xs text-muted">
              Some screens take about {Math.round(need.slow.seconds)} s to load. {slowCause(need.slow)}
            </span>
          </span>
        </div>
      )}
    </Appearing>
  );
}
