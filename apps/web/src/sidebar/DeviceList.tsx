// The device chip's list: All devices (the hold) on top, then each computer of the cluster with its switch, then Connect a device and the Cluster page.
import { useRead, useServes } from '@handline/app-data';
import { Layers, MoreHorizontal, Plus, Server, TriangleAlert } from 'lucide-react';
import { KIND_ICON, OnSwitch, refused } from '#src/settings/DeviceControls.tsx';
import { useDevices, useHold, useStartsHeld, type CpuLimit, type DeviceRow } from '#src/settings/data/devices.ts';
import { Menu, MenuItem, MenuLabel } from '#src/ui/Menu.tsx';
import { openSettings } from '#src/settings/open.ts';
import { openPairSheet } from '#src/settings/PairSheet.tsx';
import { confirm } from '#src/ui/modal.tsx';
import { Toggle } from '#src/ui/Toggle.tsx';
import { WorkspaceMark } from '#src/workspace/WorkspaceMark.tsx';

// Accounts here log in on this Mac only: another machine's login is done on that machine.
const FIX: Partial<Record<DeviceRow['blockers'][number]['kind'], { label: string; go: () => void }>> = {
  login: { label: 'Log in', go: () => openSettings({ section: 'accounts' }) },
};
const fixOn = (r: DeviceRow, kind: DeviceRow['blockers'][number]['kind']) => (r.here ? FIX[kind] : undefined);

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
  const flipAll = (on: boolean) =>
    on
      ? void hold(false).catch(refused)
      : void confirm({
          title: 'Turn all devices off?',
          message: 'Nothing new starts. Turns in progress finish.',
          confirmText: 'Turn off',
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
          </div>
          <div className="my-1 border-t border-border" />
        </>
      )}
      {rows.map((r) => (
        <Machine key={r.id} r={r} q={q} dim={held === 'hold'} alone={alone} />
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

function Machine({ r, q, dim, alone }: { r: DeviceRow; q: ReturnType<typeof useDevices>; dim: boolean; alone: boolean }) {
  const Icon = KIND_ICON[r.kind ?? 'mac'];
  const limit = r.node?.cpu_limit_pct ?? null;
  const busy = r.node?.cpu_hour_pct ?? null;
  const projects = useRead('workspaces.list', {}).data?.workspaces.filter((w) => !!r.node && w.machine === r.node.id) ?? [];
  return (
    <div className={`flex flex-col gap-0.5 px-2 py-1.5 ${dim ? 'opacity-50' : ''}`}>
      <div className="flex items-center gap-2">
        <Icon size={14} className="shrink-0 text-muted" />
        <span className="truncate text-fg">{r.name}</span>
        {r.here && !alone && <span className="shrink-0 rounded border border-border px-1 text-xs text-muted">This Mac</span>}
        <span className="flex-1" />
        {r.state === 'offline' && (
          <span className="flex shrink-0 items-center gap-1 text-xs text-warning">
            <TriangleAlert size={12} />
            Offline
          </span>
        )}
        {busy != null && r.state !== 'offline' && (
          <span title="Last hour" className="shrink-0 text-xs text-muted tabular-nums">
            CPU {busy}%
          </span>
        )}
        {dim ? (
          <Toggle on={!!r.on} label={`${r.name}: On or Off`} disabled onChange={() => {}} />
        ) : (
          <OnSwitch row={r} busy={q.pending !== null} last={r.on === true && q.onCount === 1} setOn={(on) => q.setOn(r, { on })} />
        )}
        {!alone && <CpuMenu r={r} limit={limit} set={(pct) => void q.setCpuLimit(r, pct).catch(refused)} />}
      </div>
      {projects.length > 0 && (
        <span className="flex min-w-0 flex-wrap gap-x-3 gap-y-0.5 pl-6 text-xs text-muted">
          {projects.map((w) => (
            <span key={w.key} className="flex min-w-0 items-center gap-1">
              <WorkspaceMark ws={w.key} name={w.name} />
              <span className="truncate">{w.name}</span>
            </span>
          ))}
        </span>
      )}
      {r.blockers.map((b) => {
        const fix = fixOn(r, b.kind);
        return (
          <span key={b.kind} className="flex gap-2 pl-6 text-xs">
            <span className="text-warning">{b.text}</span>
            {fix ? (
              <button type="button" onClick={fix.go} className="text-accent hover:underline">
                {fix.label}
              </button>
            ) : (
              FIX[b.kind] && <span className="text-muted">Log in on {r.name}</span>
            )}
          </span>
        );
      })}
    </div>
  );
}

const LIMITS: { pct: CpuLimit; label: string }[] = [
  { pct: 25, label: '25%' },
  { pct: 50, label: '50%' },
  { pct: 75, label: '75%' },
  { pct: null, label: 'No limit' },
];

function CpuMenu({ r, limit, set }: { r: DeviceRow; limit: CpuLimit; set: (pct: CpuLimit) => void }) {
  return (
    <Menu
      align="end"
      trigger={
        <button type="button" aria-label={`${r.name}: more`} className="shrink-0 rounded text-muted hover:text-fg">
          <MoreHorizontal size={14} />
        </button>
      }
    >
      <MenuLabel>{r.name} · CPU limit</MenuLabel>
      {LIMITS.map((l) => (
        <MenuItem key={l.label} checked={l.pct === limit} disabled={!r.mine} onClick={() => set(l.pct)}>
          {l.label}
        </MenuItem>
      ))}
    </Menu>
  );
}
