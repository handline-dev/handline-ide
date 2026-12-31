// Each machine of the cluster's update in the status bar's update popover: done with a check, updating with its bar, or waiting.
import { KIND_ICON } from '#src/settings/DeviceControls.tsx';
import { UpdateBar } from '#src/ui/UpdateProgress.tsx';
import type { ClusterUpdateStep, UpdateMachine } from '#src/settings/data/clusterUpdate.ts';

/** The update's title and how far it is: "Updating to 0.1.887", "0 of 2 done". */
export function UpdateTitle({ step, version }: { step: ClusterUpdateStep; version?: string }) {
  return (
    <div className="flex items-baseline justify-between gap-3">
      <h2 className="text-base font-semibold">{version ? `Updating to ${version}` : 'Updating'}</h2>
      {step.total > 1 && <span className="text-sm text-muted tabular-nums">{`${step.done} of ${step.total} done`}</span>}
    </div>
  );
}

/** The machines of the run; an offline one, not counted, is left to Devices. */
export function UpdateSteps({ step }: { step: ClusterUpdateStep }) {
  return (
    <ol className="flex flex-col gap-1 text-sm">
      {step.machines
        .filter((m) => m.wait !== 'offline')
        .map((m) => {
          return (
            <li key={m.id} className="flex h-7 items-center gap-2.5">
              <KindMark kind={m.kind} />
              <span className="min-w-0 flex-1 truncate text-fg">{m.here ? 'This Mac' : m.name}</span>
              {!m.done && <UpdateBar phase={m.phase} share={m.share} wait={!!m.wait} />}
            </li>
          );
        })}
    </ol>
  );
}

function KindMark({ kind }: { kind: UpdateMachine['kind'] }) {
  const Icon = KIND_ICON[kind ?? 'mac'];
  return <Icon size={14} className="shrink-0 text-muted" aria-hidden />;
}
