// Settings > Devices: the devices as one list with their load, this Mac first: agents working of all, CPU and memory as a bar and a
// percent (amber with a warning mark over 80%), and where it stands in an update. A row opens its page.
import { ChevronRight, RotateCw, TriangleAlert } from 'lucide-react';
import type { MouseEvent } from 'react';
import { useNameOf, useRead } from '@handline/app-data';
import { ago, clockOrDay } from '@handline/app-core/shared';
import type { UpdateMachine } from '#src/settings/data/clusterUpdate.ts';
import { tooOld, useAlone, type DeviceRow } from '#src/settings/data/devices.ts';
import { KIND_ICON, KIND_WORD, refused } from '#src/settings/DeviceControls.tsx';
import { Button } from '#src/ui/Button.tsx';
import { DeviceFailedLine, failedOn } from '#src/settings/DeviceResult.tsx';
import { useDeviceUpdating } from '#src/settings/DeviceUpdate.tsx';
import { SharedMark } from '#src/settings/SharedMark.tsx';
import { UpdateBar } from '#src/ui/UpdateProgress.tsx';

const HOT = 80;
const GRID = 'flex items-center gap-2';

export function ClusterHead() {
  return (
    <div className={`${GRID} border-b border-border px-4 py-2 text-xs text-muted`}>
      <span className="min-w-20 flex-1">Device</span>
      <span className="w-28 shrink-0">Agents</span>
      <span className="hidden w-20 shrink-0 @lg:block">CPU</span>
      <span className="hidden w-20 shrink-0 @xl:block">Memory</span>
      <span className="w-40 min-w-6 shrink" />
    </div>
  );
}

export function ClusterRow({
  r,
  open,
  update,
  busy,
  lit,
  machine,
}: {
  r: DeviceRow;
  open: () => void;
  update: () => Promise<void>;
  busy: boolean;
  /** Lit for a moment: it just joined. */
  lit: boolean;
  /** Where it stands in the update run under way, when it is part of it. */
  machine?: UpdateMachine;
}) {
  const Icon = KIND_ICON[r.kind ?? 'desktop'];
  const n = r.node;
  // A machine restarting into its update is not offline.
  const on = r.online || !!n?.updating;
  const dash = <span className="text-muted">—</span>;
  const failedUpdate = failedOn(r)?.kind === 'update';
  // Another person's row says nothing about updates.
  const failed = failedOn(r) && (!failedUpdate || r.mayUpdate);
  // A press under way says so, over the failure before it.
  const { on: updating } = useDeviceUpdating(r);
  const running = updating || (!!machine && !machine.done);
  const retry = failedUpdate && r.mayUpdate && r.online && !running;
  const again = (e: MouseEvent) => {
    e.stopPropagation();
    void update().catch(refused);
  };
  const live = r.online;
  const nameOf = useNameOf();
  const alone = useAlone();
  const paired = useRead('devices.list', {}).data?.devices.find((d) => d.id === r.id);
  const waiting = paired?.share_approval?.state === 'waiting';
  const hereWord = alone ? 'This Mac' : 'this Mac';
  const seen = r.since ? `Seen ${ago(r.since)}` : 'Never seen';
  const notes = [
    r.person && !alone ? nameOf(r.person) : null,
    waiting ? 'waiting for approval' : null,
    r.here ? hereWord : null,
    !on && !r.runner ? seen : null,
    r.runner && on && r.on === false ? 'off' : null,
    !r.runner && on ? 'controls only' : null,
  ].filter((x): x is string => !!x);
  return (
    <div
      data-device={r.id}
      role="button"
      tabIndex={0}
      onClick={open}
      onKeyDown={(e) => e.key === 'Enter' && e.target === e.currentTarget && open()}
      className={`${GRID} min-h-14 cursor-default border-b border-border px-4 text-sm last:border-b-0 transition-colors duration-700 hover:bg-hover/30 ${busy ? 'opacity-50' : ''} ${lit ? 'bg-selected' : ''}`}
    >
      <span className="flex min-w-20 flex-1 items-center gap-2">
        <Icon size={16} role="img" aria-label={KIND_WORD[r.kind ?? 'desktop']} className="shrink-0 text-muted" />
        <span className="flex min-w-0 flex-col">
          <span className="flex min-w-0 items-center gap-1.5">
            <span className="truncate text-fg" title={n?.version ? `${r.name} · ${n.version.split('+')[0]}` : r.name}>
              {r.name}
            </span>
            <SharedMark node={n?.id} className="text-xs" />
          </span>
          {failed && !running ? <DeviceFailedLine row={r} /> : <span className="truncate text-xs text-muted">{notes.join(' · ')}</span>}
        </span>
      </span>
      <span className="w-28 shrink-0 whitespace-nowrap tabular-nums text-fg">
        {live && n?.agents ? (
          `${n.agents.working} working / ${n.agents.total}`
        ) : !on && r.runner ? (
          <span className="flex items-center gap-1 text-warning">
            <TriangleAlert size={12} />
            {r.since ? `Offline ${clockOrDay(r.since)}` : 'Offline'}
          </span>
        ) : (
          dash
        )}
      </span>
      <span className="hidden w-20 shrink-0 @lg:block">{live && n?.cpu_pct != null ? <Bar pct={n.cpu_pct} label="CPU" /> : dash}</span>
      <span className="hidden w-20 shrink-0 @xl:block">{live && n?.mem_pct != null ? <Bar pct={n.mem_pct} label="Memory" /> : dash}</span>
      <span className="flex w-40 min-w-6 shrink items-center justify-end gap-2">
        {retry ? (
          <Button icon={<RotateCw />} disabled={busy} onClick={again}>
            Try again
          </Button>
        ) : (
          <UpdateWord r={r} machine={machine} />
        )}
        <ChevronRight size={14} className="shrink-0 text-muted" />
      </span>
    </div>
  );
}

/** Where the row stands in an update, on the person's own devices; else that it is too old for new tasks. */
function UpdateWord({ r, machine }: { r: DeviceRow; machine?: UpdateMachine }) {
  const { on, share, restarting } = useDeviceUpdating(r);
  const running = r.mayUpdate && (on || (!!machine && !machine.done));
  if (running) {
    if (!on && machine?.wait === 'offline') return <span className="truncate text-xs text-muted">{WAITS.offline}</span>;
    return <UpdateBar share={share ?? machine?.share} wait={!on && !!machine?.wait} restarting={on ? restarting : machine?.restarting} />;
  }
  if (!tooOld(r)) return null;
  return (
    <span className="flex items-center gap-1 whitespace-nowrap text-warning-text">
      <TriangleAlert size={14} className="shrink-0" />
      Too old for new tasks
    </span>
  );
}

const WAITS = { next: 'Next', offline: 'When it is back online' } as const;

/** The colour the list gives a share in use: amber past HOT; a device's page shows its bars in it too. */
export const hotTone = (pct: number): 'ok' | 'warn' => (pct > HOT ? 'warn' : 'ok');

/** A share in use as a bar and a percent; past 80% the bar is amber with a warning mark. */
export function Bar({ pct, label }: { pct: number; label: string }) {
  const hot = pct > HOT;
  return (
    <span className="flex items-center gap-1" aria-label={`${label} ${pct}%`}>
      <span className="h-1.5 w-6 shrink-0 overflow-hidden rounded-full bg-border">
        <span className={`block h-full ${hot ? 'bg-warning' : 'bg-fg/70'}`} style={{ width: `${Math.min(pct, 100)}%` }} />
      </span>
      <span className="w-8 text-right tabular-nums text-fg">{pct}%</span>
      {hot && <TriangleAlert size={14} aria-label="High" className="shrink-0 text-warning-text" />}
    </span>
  );
}
