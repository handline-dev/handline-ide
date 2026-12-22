// The box beside the pointer on a Usage chart: the time it is on, what each line reads there, and the resets near it.
import { clockOrDay, dateTime } from '@handline/app-core/shared';
import { shownLeft } from '@handline/app-core/usage';
import { RotateCcw } from 'lucide-react';
import { ToolMark } from '#src/usage/ToolMark.tsx';
import { lookOf } from '#src/usage/tools.ts';

type Reading = { vendor: string; left: number; since?: string };

export function PlotReading({
  at,
  guess,
  part,
  readings,
  several,
  resets,
}: {
  at: string;
  guess: boolean;
  /** How far across the chart, 0 to 1. */
  part: number;
  readings: Reading[];
  /** The chart has more than one line, so each reading says whose it is, even one alone. */
  several: boolean;
  resets: string[];
}) {
  const middle = readings.reduce((sum, r) => sum + r.left, 0) / Math.max(1, readings.length);
  return (
    <span
      aria-live="polite"
      className="pointer-events-none absolute z-10 rounded-md border border-border bg-bg px-2 py-1 text-xs whitespace-nowrap text-fg shadow-popover"
      style={{
        left: `${part * 100}%`,
        top: `${100 - middle}%`,
        transform: `translate(${part > 0.7 ? 'calc(-100% - 8px)' : '8px'}, -50%)`,
      }}
    >
      <span className="block">
        {dateTime(at)}
        {!several && readings.map((r) => ` · ${shownLeft(r.left)}% left`)}
        {guess && <span className="text-muted"> (guess)</span>}
      </span>
      {several &&
        readings.map((r) => (
          <span key={r.vendor} className="flex items-center gap-1 tabular-nums">
            <ToolMark vendor={r.vendor} size={11} />
            {lookOf(r.vendor).name} · {shownLeft(r.left)}% left
            {r.since && <span className="text-muted"> · read {clockOrDay(r.since)}</span>}
          </span>
        ))}
      {resets.map((words) => (
        <span key={words} className="flex items-center gap-1 text-muted">
          <RotateCcw size={11} className="shrink-0" />
          {words}
        </span>
      ))}
    </span>
  );
}
