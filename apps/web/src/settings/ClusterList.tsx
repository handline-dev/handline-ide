// Settings > Devices: the devices as one list with their load, this Mac first: agents working of all, CPU and memory as a bar and a
// percent (amber with a warning mark over 80%), and Update when it is behind. A row opens its page.
import { ChevronRight, Crown, Download, RefreshCw, RotateCw, TriangleAlert } from 'lucide-react';
import { type MouseEvent, useState } from 'react';
import { useNameOf } from '@handline/app-data';
import { ago, clockOrDay } from '@handline/app-core/shared';
import type { UpdateMachine } from '#src/settings/data/clusterUpdate.ts';
import { hasUpdate, othersDevice, useAlone, type DeviceRow } from '#src/settings/data/devices.ts';
import { KIND_ICON, KIND_WORD, refused } from '#src/settings/DeviceControls.tsx';
import { Button } from '#src/ui/Button.tsx';
import { DeviceFailedLine, failedOn } from '#src/settings/DeviceResult.tsx';
import { AfterMainBox, DeviceUpdate } from '#src/settings/DeviceUpdate.tsx';
import { shell } from '#src/shell.ts';
import { updateReady, useShellUpdate } from '#src/sidebar/UpdateButton.tsx';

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
  updating,
  afterMain,
  lit,
  machine,
}: {
  r: DeviceRow;
  open: () => void;
  update: () => Promise<void>;
  busy: boolean;
  /** Its Update is on its way to the daemon. */
  updating: boolean;
  /** Level with the main while the main has a newer version to take: the main's version and name, else null. */
  afterMain: { version: string; main: string } | null;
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
  const [restarting, setRestarting] = useState(false);
  const press = (e: MouseEvent) => {
    e.stopPropagation();
    if (updating || restarting || n?.updating) return;
    if (!restart) return void update().catch(refused);
    setRestarting(true);
    void (shell()?.updateAct?.('restart') ?? Promise.resolve()).catch(refused).finally(() => setRestarting(false));
  };
  const behind = hasUpdate(r) && r.may.includes('update');
  const failedUpdate = failedOn(r)?.kind === 'update';
  const retry = failedUpdate && r.mayUpdate && r.online;
  // This Mac's app has its update downloaded: the row restarts into it, as the status bar does.
  const shellUpdate = useShellUpdate();
  const restart = r.here && updateReady(shellUpdate);
  const live = r.online;
  const nameOf = useNameOf();
  const alone = useAlone();
  const hereWord = alone ? 'This Mac' : 'this Mac';
  const seen = r.since ? `Seen ${ago(r.since)}` : 'Never seen';
  const notes = [
    r.person && !alone ? nameOf(r.person) : null,
    r.here ? hereWord : null,
    !on && !r.runner ? seen : null,
    r.runner && on && r.on === false ? 'off' : null,
    !r.runner && on ? 'controls only' : null,
  ].filter((x): x is string => !!x);
  const held = !r.mayUpdate ? `Only ${r.person ? nameOf(r.person) : 'the owner'} can update it` : `Updates once ${r.name} is back online`;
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
            {r.master && !alone && (
              <Crown size={14} role="img" aria-label="Main" className="shrink-0 text-fg">
                <title>Main</title>
              </Crown>
            )}
          </span>
          {failedOn(r) ? <DeviceFailedLine row={r} /> : <span className="truncate text-xs text-muted">{notes.join(' · ')}</span>}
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
        <DeviceUpdate row={r} offer={behind || restart || retry} machine={machine}>
          {behind && !restart && (!r.mayUpdate || !on) ? (
            <span title={held} onClick={(e) => e.stopPropagation()}>
              <Button icon={<Download />} disabled>
                Update
              </Button>
            </span>
          ) : behind || restart || retry ? (
            <Button
              icon={restart ? <RefreshCw /> : failedUpdate ? <RotateCw /> : <Download />}
              disabled={busy}
              busy={restarting}
              onClick={press}
            >
              {restart ? 'Restart' : failedUpdate ? 'Try again' : 'Update'}
            </Button>
          ) : othersDevice(r) && r.behind ? (
            <span className="flex items-center gap-1 text-warning-text">
              <TriangleAlert size={14} />
              Other version
            </span>
          ) : (
            afterMain && <AfterMainBox title={`Takes ${afterMain.version} once ${afterMain.main} updates`} />
          )}
        </DeviceUpdate>
        <ChevronRight size={14} className="shrink-0 text-muted" />
      </span>
    </div>
  );
}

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
