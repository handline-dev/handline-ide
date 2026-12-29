// Each machine of the cluster's update in the status bar's update popover: done with a check, updating with its percent, or what it waits for.
import { Check, LoaderCircle } from 'lucide-react';
import { KIND_ICON } from '#src/settings/DeviceControls.tsx';
import type { ClusterUpdateStep, UpdateMachine } from '#src/settings/data/clusterUpdate.ts';

/** The small line under a machine's name, and the state word at its right; a waiting one has none. */
function lineOf(m: UpdateMachine): { what: string; state: string } {
  if (m.done) return { what: 'Updated', state: 'Done' };
  if (m.wait) return { what: 'Next', state: '' };
  const restarting = m.share === undefined;
  return {
    what: restarting ? 'restarting' : 'updating',
    state: m.share === undefined ? 'Restarting' : `${Math.round(m.share * 100)}%`,
  };
}

/** The update's title and how far it is: "Updating to 0.1.887", "0 of 2 done". */
export function UpdateTitle({ step, version }: { step: ClusterUpdateStep; version?: string }) {
  return (
    <div className="flex flex-col">
      <h2 className="text-base font-semibold">{version ? `Updating to ${version}` : 'Updating'}</h2>
      {step.total > 1 && <span className="text-sm text-muted tabular-nums">{`${step.done} of ${step.total} done`}</span>}
    </div>
  );
}

/** The machines of the run; an offline one, not counted, is left to Devices. */
export function UpdateSteps({ step }: { step: ClusterUpdateStep }) {
  return (
    <ol className="flex flex-col gap-2.5 text-sm">
      {step.machines
        .filter((m) => m.wait !== 'offline')
        .map((m) => {
          const { what, state } = lineOf(m);
          return (
            <li key={m.id} className="flex items-center gap-2.5">
              <StepMark m={m} />
              <span className="flex min-w-0 flex-1 flex-col">
                <span className="truncate text-fg">{m.here ? 'This Mac' : m.name}</span>
                <span className="truncate text-xs text-muted">{what}</span>
              </span>
              <span className={`shrink-0 tabular-nums ${m.done ? 'text-muted' : 'text-fg'}`}>{state}</span>
            </li>
          );
        })}
    </ol>
  );
}

function StepMark({ m }: { m: UpdateMachine }) {
  if (m.done) return <Check size={14} className="shrink-0 text-muted" aria-label="Done" />;
  if (m.wait) return <KindMark kind={m.kind} />;
  return <LoaderCircle size={14} className="shrink-0 animate-spin motion-reduce:animate-none" aria-label="Updating" />;
}

function KindMark({ kind }: { kind: UpdateMachine['kind'] }) {
  const Icon = KIND_ICON[kind ?? 'mac'];
  return <Icon size={14} className="shrink-0" aria-hidden />;
}

/** The whole update in words: the machines done of all and its percent, or Updating and its percent when it takes one machine. */
export function wholeLabel(step: ClusterUpdateStep | undefined, share: number | undefined): string {
  const pct = (s: number | undefined) => (s === undefined ? '' : ` ${Math.round(s * 100)}%`);
  if (!step || step.total < 2) return `Updating${pct(share)}`;
  return `Updating ${step.done}/${step.total} ·${pct(step.fraction)}`;
}
