// Settings > Cluster: its name, then every device in one list with its load and version (ClusterList), this Mac first; a row opens its
// page. Under it, where agents run; at the foot, the battery switch, Auto or Manual for a lent Mac taking the master's build, and the
// reclaim time.
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { useServes, useSettings, useWrite, why } from '@handline/app-data';
import { ClusterHead, ClusterRow } from '#src/settings/ClusterList.tsx';
import { useSetOne } from '#src/settings/data/setOne.ts';
import { prompt } from '#src/ui/modal.tsx';
import { toast } from '#src/ui/toast.tsx';
import { ListLoading } from '#src/ui/Loading.tsx';
import { APP_LOCALE } from '@handline/app-core';
import { ArchiveX, BatteryCharging, ChevronRight, Download, Link2, Plus, RefreshCw, Timer, Zap } from 'lucide-react';
import { useEffect, useState } from 'react';
import { AgentPlacement } from '#src/settings/AgentPlacement.tsx';
import { DevicePage } from '#src/settings/DevicePage.tsx';
import { MODE_WORD, OFF_TEXT, confirmRevoke, eachOf, refused } from '#src/settings/DeviceControls.tsx';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';
import { openPairSheet } from '#src/settings/PairSheet.tsx';
import { joinWithLink } from '#src/connection/join.tsx';
import { useLitDevice } from '#src/settings/data/litDevice.ts';
import { shell } from '#src/shell.ts';
import { MASTER, MODES, markSetAsideSeen, useDevices, useSetAside, type DeviceRow, type Mode } from '#src/settings/data/devices.ts';
import { Block, Setting } from '#src/settings/Meter.tsx';
import { Expert } from '#src/ui/Expert.tsx';
import { Button } from '#src/ui/Button.tsx';
import { NumberStepper } from '#src/ui/NumberStepper.tsx';
import { Toggle } from '#src/ui/Toggle.tsx';
import { ContextMenu, MenuItem, MenuSeparator } from '#src/ui/Menu.tsx';
import { confirm } from '#src/ui/modal.tsx';
import { Segmented } from '#src/ui/Segmented.tsx';

const BUILD_MODES = ['auto', 'manual'] as const;

type Devices = ReturnType<typeof useDevices>;

/** Sets each row's mode, past any that fail; Off asks once for all of them. */
function setAll({ rows, mode, q, done }: { rows: DeviceRow[]; mode: Mode; q: Devices; done?: () => void }) {
  const go = async () => {
    await eachOf(rows, (r) => q.setMode(r, mode), `set to ${MODE_WORD[mode]}`);
    done?.();
  };
  if (mode !== 'off') return void go().catch(refused);
  void confirm({
    title: rows.length === 1 ? `Turn ${rows[0].name} off?` : `Turn ${rows.length} devices off?`,
    message: OFF_TEXT,
    confirmText: 'Turn off',
    run: go,
  });
}

function RowMenu({ r, q, open }: { r: DeviceRow; q: Devices; open: () => void }) {
  return (
    <>
      <MenuItem onClick={open}>Open</MenuItem>
      {r.runner && r.mine && (
        <>
          <MenuSeparator />
          {MODES.map((m) => (
            <MenuItem key={m} checked={r.mode === m} disabled={r.master && m === 'off'} onClick={() => setAll({ rows: [r], mode: m, q })}>
              {MODE_WORD[m]}
            </MenuItem>
          ))}
        </>
      )}
      {!r.master && (
        <>
          <MenuSeparator />
          <MenuItem danger onClick={() => confirmRevoke([r], q.revoke)}>
            Revoke…
          </MenuItem>
        </>
      )}
    </>
  );
}

function Row({ r, q, open }: { r: DeviceRow; q: Devices; open: () => void }) {
  const lit = useLitDevice({ id: r.id, here: r.here });
  const busy = [`mode:${r.id}`, `revoke:${r.id}`, `update:${r.id}`].includes(q.pending ?? '');
  return (
    <ContextMenu items={<RowMenu r={r} q={q} open={open} />}>
      <ClusterRow r={r} open={open} busy={busy} lit={lit} update={() => q.update(r)} />
    </ContextMenu>
  );
}

/** What holds for every lent device: the battery switch, Auto or Manual for the master's build, and under Expert the reclaim time. */
function AllDevices({ q }: { q: Devices }) {
  return (
    <Block title="Every lent device" icon={<Zap size={16} />}>
      <Setting title="Turn off on battery" icon={<BatteryCharging size={14} />} note="Back to Run when plugged in again.">
        <Toggle
          label="Turn off on battery"
          on={q.battery}
          disabled={q.pending !== null}
          onChange={(on) => void q.setBattery(on).catch(refused)}
        />
      </Setting>
      <Setting title="Take the master's build" icon={<RefreshCw size={14} />} note="A lent Mac on another build restarts on the master's.">
        <Segmented
          label="Take the master's build"
          value={q.buildAuto ? 'auto' : 'manual'}
          options={BUILD_MODES}
          word={(m) => (m === 'auto' ? 'Auto' : 'Manual')}
          onChange={(m) => q.pending === null && (m === 'auto') !== q.buildAuto && void q.setBuildAuto(m === 'auto').catch(refused)}
        />
      </Setting>
      <Expert>
        <Setting title="Hand work over after offline for" icon={<Timer size={14} />}>
          <span className="flex items-center gap-2 text-sm">
            <NumberStepper
              value={Math.round(q.reclaimS / 60)}
              min={1}
              max={1440}
              label="Hand work over after offline for"
              disabled={q.pending !== null}
              onCommit={(m) => q.setReclaimS(m * 60)}
            />
            min
          </span>
        </Setting>
      </Expert>
    </Block>
  );
}

/** The list, or one device's page: `open` is the device Settings was opened on. */
export function DevicesTab({ open: start }: { open?: string }) {
  const q = useDevices();
  const [open, setOpen] = useState<string | null>(start ?? null);
  const [showOld, setShowOld] = useState(false);
  const keep = useKeepPlace(showOld);
  const all = useWrite('devices.update_all');
  const page = open ? q.rows.find((r) => r.id === open || (open === MASTER && r.master)) : undefined;
  if (page) return <DevicePage row={page} q={q} back={() => setOpen(null)} />;
  const recent = q.rows.filter((r) => !r.stale);
  const old = q.rows.filter((r) => r.stale);
  const behind = q.rows.some((r) => r.load?.online && r.load.updateTo && r.load.updateTo !== r.load.version);
  const list = (items: DeviceRow[]) => (
    <div className="flex flex-col">
      <ClusterHead />
      {items.map((r) => (
        <Row key={r.id} r={r} q={q} open={() => setOpen(r.id)} />
      ))}
    </div>
  );
  return (
    <SettingsPage keep="settings-devices" title="Cluster">
      <SetAsideNote />
      <ClusterName />
      <div className="flex items-center gap-2">
        <h2 className="flex-1 text-xs font-medium text-muted">Devices</h2>
        {shell()?.joinCluster && (
          <Button onClick={() => void joinWithLink()}>
            <Link2 size={14} />
            Join with a link
          </Button>
        )}
        <Button icon={<Plus />} onClick={() => void openPairSheet()}>
          Connect a device
        </Button>
        {behind && (
          <Button
            variant="primary"
            icon={<Download />}
            busy={all.isPending}
            onClick={() => all.mutate({}, { onError: (e) => toast(`Update all failed: ${why(e)}`, { tone: 'warning' }) })}
          >
            Update all
          </Button>
        )}
      </div>
      {q.loading && <ListLoading rows={3} label="Loading devices" />}
      {q.error && <p className="text-sm text-danger">Devices did not load.</p>}
      {recent.length > 0 && list(recent)}
      {old.length > 0 && (
        <div className="flex flex-col gap-2">
          <div className="flex items-center gap-3 text-sm">
            <button
              type="button"
              {...keep}
              aria-expanded={showOld}
              onClick={() => setShowOld((v) => !v)}
              className="flex flex-1 items-center gap-2 text-left text-muted hover:text-fg"
            >
              <ChevronRight size={14} className={showOld ? 'rotate-90' : ''} />
              {old.length} not seen for over 30 days
            </button>
            <Button disabled={q.pending !== null} onClick={() => confirmRevoke(old, q.revoke)}>
              Revoke all {old.length}
            </Button>
          </div>
          {showOld && list(old)}
        </div>
      )}
      <AgentPlacement rows={q.rows} />
      <AllDevices q={q} />
    </SettingsPage>
  );
}

/** The cluster's name, renamed by its owner (setting cluster_name). */
function ClusterName() {
  const name = useSettings().data?.values.cluster_name ?? '';
  const setOne = useSetOne();
  const owner = useServes('settings.set').served;
  const rename = async () => {
    const next = (await prompt({ title: 'Rename the cluster', initial: name, submitText: 'Rename' }))?.trim();
    if (!next || next === name) return;
    setOne.setAsync('cluster_name', next).catch((e: unknown) => toast(`It was not renamed: ${why(e)}`, { tone: 'warning' }));
  };
  return (
    <div className="flex min-h-11 items-center gap-4 border-b border-border text-sm">
      <span className="w-52 shrink-0 text-fg">Name</span>
      <span className="flex-1 text-fg">{name}</span>
      {owner && <Button onClick={() => void rename()}>Rename</Button>}
    </div>
  );
}

/** A board set aside: which machine was the master until when, and where the board is now. */
function SetAsideNote() {
  const a = useSetAside();
  const key = a?.key;
  useEffect(() => {
    if (key) markSetAsideSeen(key);
  }, [key]);
  if (!a) return null;
  const until = new Date(a.since).toLocaleString(APP_LOCALE, { dateStyle: 'medium', timeStyle: 'short' });
  return (
    <p role="note" className="flex items-start gap-2 rounded-md border border-border px-3 py-2 text-sm text-fg">
      <ArchiveX size={16} className="mt-0.5 shrink-0 text-warning" />
      <span>
        {a.name} was the master until {until}. Its board was set aside{a.master ? `; the board is now on ${a.master}` : ''}.
      </span>
    </p>
  );
}
