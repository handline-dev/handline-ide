// The device chip's list: each computer of the cluster with its state (its name opens its page), then Connect a device and the Cluster page.
import { MoreHorizontal, Plus, Server, TriangleAlert, Users } from 'lucide-react';
import { KIND_ICON } from '#src/settings/DeviceControls.tsx';
import { othersDevice, useDevices, toFix, type DeviceRow } from '#src/settings/data/devices.ts';
import { CpuMenu } from '#src/settings/CpuMenu.tsx';
import { PersonMark } from '#src/settings/MachineItem.tsx';
import { openSettings } from '#src/settings/open.ts';
import { openPairSheet } from '#src/settings/PairSheet.tsx';
import { SharedMark } from '#src/settings/SharedMark.tsx';
import { ShareWaiting } from '#src/settings/ShareRow.tsx';
import { useShare } from '#src/settings/data/share.ts';
import { ThisMacMode } from '#src/settings/ThisMacMode.tsx';
import { Toggle } from '#src/ui/Toggle.tsx';

/** `chip`: the control that opened the list, where a mode change asks. */
export function DeviceList({ close, chip }: { close: () => void; chip: () => HTMLElement | null }) {
  const q = useDevices();
  const rows = q.rows.filter((r) => r.runner);
  const alone = rows.length <= 1;
  const here = rows.find((r) => r.here);
  const connect = () => {
    close();
    void openPairSheet();
  };
  const openCluster = () => {
    close();
    openSettings({ section: 'devices' });
  };
  const machine = (r: DeviceRow) => (
    <Machine
      key={r.id}
      r={r}
      q={q}
      alone={alone}
      open={() => {
        close();
        openSettings({ section: 'devices', device: r.id });
      }}
    />
  );
  return (
    <div className="flex w-88 flex-col text-sm">
      {here && machine(here)}
      {here?.mine && <ThisMacMode anchor={chip} done={close} />}
      {here?.node && here.mine && <ShareHere row={here} close={close} />}
      <div className="my-1 border-t border-border" />
      {rows.filter((r) => r !== here).map(machine)}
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

/** This Mac's Share, the switch its page has; its window opens over the closed list. */
function ShareHere({ row, close }: { row: DeviceRow; close: () => void }) {
  const share = useShare(row);
  const turn = (next: boolean) => {
    close();
    share.turn(next);
  };
  return (
    <>
      <div className="my-1 border-t border-border" />
      <div className="flex h-8 items-center gap-2 px-2 text-fg">
        <Users size={14} className="shrink-0 text-muted" />
        <span className="flex-1">Share this Mac</span>
        <Toggle label="Share this Mac" on={share.on} disabled={share.disabled} onChange={turn} />
      </div>
      {share.waiting && (
        <div className="pb-1.5 pr-2 pl-7.5 text-xs text-muted">
          <ShareWaiting />
        </div>
      )}
    </>
  );
}

type MachineProps = { r: DeviceRow; q: ReturnType<typeof useDevices>; alone: boolean; open: () => void };

function Machine({ r, q, alone, open }: MachineProps) {
  const Icon = KIND_ICON[r.kind ?? 'mac'];
  const fix = toFix(r);
  const busy = r.node?.cpu_hour_pct ?? null;
  const others = othersDevice(r);
  return (
    <div className="flex flex-col px-2 py-1.5">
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
        <SharedMark node={r.node?.id} className="text-xs" />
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
