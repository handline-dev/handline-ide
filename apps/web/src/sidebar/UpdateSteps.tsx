// Each machine of the cluster's update in the status bar's update popover: done with a check, or updating with its percent.
import { Check, LoaderCircle } from 'lucide-react';
import type { ClusterUpdateStep } from '#src/settings/data/clusterUpdate.ts';

export function UpdateSteps({ step }: { step: ClusterUpdateStep }) {
  return (
    <ol className="flex flex-col gap-1 text-sm">
      {step.machines.map((m) => (
        <li key={m.id} className={`flex items-center gap-1.5 ${m.done ? 'text-muted' : 'text-fg'}`}>
          {m.done ? (
            <Check size={14} className="shrink-0" aria-label="Done" />
          ) : (
            <LoaderCircle size={14} className="shrink-0 animate-spin motion-reduce:animate-none" aria-label="Updating" />
          )}
          <span className="min-w-0 flex-1 truncate">{m.here ? 'This Mac' : m.name}</span>
          {!m.done && m.share !== undefined && <span className="shrink-0 tabular-nums">{Math.round(m.share * 100)}%</span>}
        </li>
      ))}
    </ol>
  );
}

/** The whole update in words: the machines done of all and its percent, or Updating and its percent when it takes one machine. */
export function wholeLabel(step: ClusterUpdateStep | undefined, share: number | undefined): string {
  const pct = (s: number | undefined) => (s === undefined ? '' : ` ${Math.round(s * 100)}%`);
  if (!step || step.total < 2) return `Updating${pct(share)}`;
  return `Updating ${step.done}/${step.total} ·${pct(step.fraction)}`;
}
