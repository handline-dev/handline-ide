// The device chip's list: All devices (the hold) on top, then each computer of the cluster with its state and switch (its name opens its page), then Connect a device and the Cluster page.
import { useServes } from '@handline/app-data';
import { Layers, MoreHorizontal, Plus, Power, Server, TriangleAlert } from 'lucide-react';
import { KIND_ICON, OnSwitch, refused } from '#src/settings/DeviceControls.tsx';
import { othersDevice, useDevices, useHold, useStartsHeld, toFix, type DeviceRow } from '#src/settings/data/devices.ts';
import { CpuMenu } from '#src/settings/CpuMenu.tsx';
import { PersonMark } from '#src/settings/MachineItem.tsx';
import { openSettings } from '#src/settings/open.ts';
import { openPairSheet } from '#src/settings/PairSheet.tsx';
import { confirmAt } from '#src/ui/confirmAt.tsx';
import { Toggle } from '#src/ui/Toggle.tsx';

export function DeviceList({ close }: { close: () => void }) {
  const q = useDevices();
  const held = useStartsHeld();
  const hold = useHold();
  const owner = useServes('daemon.pause').served;
  const rows = q.rows.filter((r) => r.runner);
  // One machine: its own switch is the whole list; All devices shows only to turn a hold back on.
  const alone = rows.length <= 1;
  const connect = () => {
    close();
    void openPairSheet();
  };
  const openCluster = () => {
    close();
    openSettings({ section: 'devices' });
  };
  const flipAll = (on: boolean, el: HTMLElement) =>
    on
      ? void hold(false).catch(refused)
      : void confirmAt(el, {
          title: 'Turn all devices off?',
          message: 'Nothing new starts · turns finish',
          confirmText: 'Turn off',
          icon: <Power />,
          run: () => hold(true),
        });
  return (
    <div className="flex w-88 flex-col text-sm">
      {(!alone || held === 'hold') && (
        <>
          <div className="flex h-9 items-center gap-2 px-2">
            <Layers size={14} className="shrink-0 text-muted" />
            <span className="flex-1 text-fg">All devices</span>
            <Toggle on={!held} label="All devices: On or Off" disabled={!owner} onChange={flipAll} />
            {/* The rows' own switches sit before their ⋯: this keeps one column. */}
            {!alone && <span className="size-3.5 shrink-0" />}
          </div>
          <div className="my-1 border-t border-border" />
        </>
      )}
      {rows.map((r) => (
        <Machine
          key={r.id}
          r={r}
          q={q}
          dim={held === 'hold'}
          alone={alone}
          open={() => {
            close();
            openSettings({ section: 'devices', device: r.id });
          }}
        />
      ))}
      <div className="my-1 border-t border-border" />
      <button type="button" onClick={connect} className="flex h-8 items-center gap-2 rounded-md px-2 text-left text-fg hover:bg-hover/30">
        <Plus size={14} className="shrink-0 text-muted" />
        Connect a device
      </button>
      {!alone && (
        <button
          type="button"
          onClick={openCluster}
          className="flex h-8 items-center gap-2 rounded-md px-2 text-left text-fg hover:bg-hover/30"
        >
          <Server size={14} className="shrink-0 text-muted" />
          Cluster
        </button>
      )}
    </div>
  );
}

type MachineProps = { r: DeviceRow; q: ReturnType<typeof useDevices>; dim: boolean; alone: boolean; open: () => void };

function Machine({ r, q, dim, alone, open }: MachineProps) {
  const Icon = KIND_ICON[r.kind ?? 'mac'];
  const fix = toFix(r);
  const busy = r.node?.cpu_hour_pct ?? null;
  const others = othersDevice(r);
  return (
    <div className={`flex flex-col px-2 py-1.5 ${dim ? 'opacity-50' : ''}`}>
      <div className="flex items-center gap-2">
        <button type="button" onClick={open} className="flex min-w-0 items-center gap-2 text-left text-fg hover:underline">
          <Icon size={14} className="shrink-0 text-muted" />
          <span className="truncate">{r.name}</span>
          {fix && <TriangleAlert size={12} aria-label={fix.text} className="shrink-0 text-warning-text" />}
        </button>
        {others && (
          <span className="text-xs">
            <PersonMark person={r.person ?? ''} size={12} first />
          </span>
        )}
        {r.here && !alone && <span className="shrink-0 rounded border border-border px-1 text-xs text-muted">This Mac</span>}
        <span className="flex-1" />
        {r.state === 'offline' && (
          <span className="flex shrink-0 items-center gap-1 text-xs text-warning-text">
            <TriangleAlert size={12} />
            Offline
          </span>
        )}
        {busy != null && r.state !== 'offline' && (
          <span title="Last hour" className="shrink-0 text-xs text-muted tabular-nums">
            CPU {busy}%
          </span>
        )}
        {others ? (
          <span className="w-9 shrink-0 text-right text-xs text-muted">{r.on ? 'On' : 'Off'}</span>
        ) : dim ? (
          <Toggle on={!!r.on} label={`${r.name}: On or Off`} disabled onChange={() => {}} />
        ) : (
          <OnSwitch row={r} busy={q.pending !== null} last={r.on === true && q.onCount === 1} setOn={(on) => q.setOn(r, { on })} />
        )}
        {others && !alone && <span className="w-3.5 shrink-0" />}
        {!alone && !others && (
          <CpuMenu
            row={r}
            q={q}
            trigger={
              <button type="button" aria-label={`${r.name}: more`} className="shrink-0 rounded text-muted hover:text-fg">
                <MoreHorizontal size={14} />
              </button>
            }
          />
        )}
      </div>
    </div>
  );
}
