// Each machine of the cluster's update in the status bar's update popover: done with a check, updating with its percent, or what it waits for.
import { Check, Crown, LoaderCircle } from 'lucide-react';
import type { ReactNode } from 'react';
import { KIND_ICON } from '#src/settings/DeviceControls.tsx';
import type { ClusterUpdateStep, UpdateMachine } from '#src/settings/data/clusterUpdate.ts';

const WAIT = { main: 'After main', idle: 'When idle', offline: 'Offline' } as const;

export function UpdateSteps({ step }: { step: ClusterUpdateStep }) {
  return (
    <ol className="flex flex-col gap-1.5 text-sm">
      {step.machines.map((m) => (
        <MachineLine key={m.id} m={m} muted={m.done || !!m.wait} icon={<StepMark m={m} />}>
          {!m.done && m.share !== undefined && `${Math.round(m.share * 100)}%`}
        </MachineLine>
      ))}
    </ol>
  );
}

function StepMark({ m }: { m: UpdateMachine }) {
  if (m.done) return <Check size={14} className="shrink-0" aria-label="Done" />;
  if (m.wait) return <KindMark kind={m.kind} />;
  return <LoaderCircle size={14} className="shrink-0 animate-spin motion-reduce:animate-none" aria-label="Updating" />;
}

export function KindMark({ kind }: { kind: UpdateMachine['kind'] }) {
  const Icon = KIND_ICON[kind ?? 'mac'];
  return <Icon size={14} className="shrink-0" aria-hidden />;
}

const idleWhy = (name: string) => `Updates once no agent works on ${name}`; // copy-ok: the agreed design's hover, says what "When idle" waits for

/** One machine: its mark, its name, Main on the main computer, and at the end `children` or what it waits for. */
export function MachineLine({
  m,
  muted,
  icon,
  children,
}: {
  m: Pick<UpdateMachine, 'name' | 'here' | 'main' | 'wait'>;
  muted: boolean;
  icon: ReactNode;
  children?: ReactNode;
}) {
  return (
    <li className={`flex items-center gap-1.5 ${muted ? 'text-muted' : 'text-fg'}`}>
      {icon}
      <span className="min-w-0 truncate">{m.here ? 'This Mac' : m.name}</span>
      {m.main && (
        <span className="flex shrink-0 items-center gap-1 text-muted">
          <Crown size={14} aria-hidden />
          Main
        </span>
      )}
      <span className="flex-1" />
      {m.wait ? (
        <span className="shrink-0 text-muted" title={m.wait === 'idle' ? idleWhy(m.here ? 'this Mac' : m.name) : undefined}>
          {WAIT[m.wait]}
        </span>
      ) : (
        <span className="shrink-0 tabular-nums">{children}</span>
      )}
    </li>
  );
}

/** The whole update in words: the machines done of all and its percent, or Updating and its percent when it takes one machine. */
export function wholeLabel(step: ClusterUpdateStep | undefined, share: number | undefined): string {
  const pct = (s: number | undefined) => (s === undefined ? '' : ` ${Math.round(s * 100)}%`);
  if (!step || step.total < 2) return `Updating${pct(share)}`;
  return `Updating ${step.done}/${step.total} ·${pct(step.fraction)}`;
}
