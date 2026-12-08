// Settings > Cluster: its name, then every device in one list with its load and version (ClusterList), this Mac first; a row opens its
// page. Under it, where agents run; at the foot, the battery switch, Auto or Manual for a lent Mac taking the master's build, and the
// reclaim time.
import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { Unfold } from '#src/ui/Grow.tsx';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { useSettings, useWrite } from '@handline/app-data';
import { useHello } from '@handline/app-react';
import { ClusterHead, ClusterRow } from '#src/settings/ClusterList.tsx';
import { useSetOne } from '#src/settings/data/setOne.ts';
import { prompt } from '#src/ui/modal.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { ListLoading } from '#src/ui/Loading.tsx';
import { blocksTurnOn } from '@handline/app-core/devices';
import { APP_LOCALE } from '@handline/app-core/shared';
import { ArchiveX, Check, ChevronRight, Download, Link2, LogOut, Pencil, Plus } from 'lucide-react';
import { useEffect, useState } from 'react';
import { DevicePage } from '#src/settings/DevicePage.tsx';
import { confirmOff, confirmRevoke, refused } from '#src/settings/DeviceControls.tsx';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';
import { openPairSheet } from '#src/settings/PairSheet.tsx';
import { joinWithLink, leaveCluster } from '#src/connection/join.tsx';
import { useCluster, useClusterName, useOwnJoined } from '#src/connection/clusters.tsx';
import { useLitDevice } from '#src/settings/data/litDevice.ts';
import { shell } from '#src/shell.ts';
import { toast } from '#src/ui/toast.tsx';
import {
  MASTER,
  markSetAsideSeen,
  updateSaid,
  useDevices,
  useSetAside,
  useUpdateFailures,
  type DeviceRow,
} from '#src/settings/data/devices.ts';
import { Block, Setting } from '#src/settings/Meter.tsx';
import { Expert } from '#src/ui/Expert.tsx';
import { Button } from '#src/ui/Button.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { NumberStepper } from '#src/ui/NumberStepper.tsx';
import { Toggle } from '#src/ui/Toggle.tsx';
import { ContextMenu, MenuItem, MenuSeparator } from '#src/ui/Menu.tsx';

type Devices = ReturnType<typeof useDevices>;

function RowMenu({ r, q, open }: { r: DeviceRow; q: Devices; open: () => void }) {
  return (
    <>
      <MenuItem onClick={open}>Open</MenuItem>
      {r.runner && r.mine && (
        <>
          <MenuSeparator />
          {r.on ? (
            <MenuItem onClick={() => confirmOff({ name: r.name, last: q.onCount === 1, run: () => q.setOn(r, { on: false }) })}>
              Turn off
            </MenuItem>
          ) : (
            <MenuItem disabled={blocksTurnOn(r.blockers)} onClick={() => void q.setOn(r, { on: true }).catch(refused)}>
              Turn on
            </MenuItem>
          )}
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
  const busy = [`on:${r.id}`, `revoke:${r.id}`, `update:${r.id}`].includes(q.pending ?? '');
  return (
    <ContextMenu items={<RowMenu r={r} q={q} open={open} />}>
      <ClusterRow r={r} open={open} busy={busy} lit={lit} update={() => q.update(r)} />
    </ContextMenu>
  );
}

/** What holds for every lent device: the battery switch, Auto or Manual for the master's build, and under Expert the reclaim time. */
function AllDevices({ q }: { q: Devices }) {
  return (
    <Block title="Every other device">
      <Setting title="Turn off on battery" note="Back on when plugged in again.">
        <Toggle
          label="Turn off on battery"
          on={q.battery}
          disabled={q.pending !== null}
          onChange={(on) => void q.setBattery(on).catch(refused)}
        />
      </Setting>
      <Setting title="Take the master's build" note="A Mac on another build restarts on the master's.">
        <Toggle
          label="Take the master's build"
          on={q.buildAuto}
          disabled={q.pending !== null}
          onChange={(on) => void q.setBuildAuto(on).catch(refused)}
        />
      </Setting>
      <Expert>
        <Setting title="Hand work over after offline for">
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
  useUpdateFailures(q.clusterUpdate);
  const cluster = useCluster();
  const ownJoined = useOwnJoined();
  const clusterName = useClusterName()?.name || 'this cluster';
  const page = open ? q.rows.find((r) => r.id === open || (open === MASTER && r.master)) : undefined;
  if (page) return <DevicePage row={page} q={q} back={() => setOpen(null)} />;
  const recent = q.rows.filter((r) => !r.stale);
  // A cluster this Mac joined (another's, or the one its own home joined) is left from here too.
  const joinedId = cluster || (ownJoined ? '' : null);
  const old = q.rows.filter((r) => r.stale);
  const updateAll = () =>
    all.mutate(
      {},
      { onSuccess: (r) => updateSaid(r).forEach((s) => toast(s.text, { tone: s.tone })), onError: (e) => toastFailed('Update failed', e) },
    );
  const behind = q.rows.some((r) => r.load?.online && r.load.updateTo && r.load.updateTo !== r.load.version);
  const moving = q.clusterUpdate && !q.clusterUpdate.ended ? q.clusterUpdate.to : ''; // loading until every machine gets there
  const list = (items: DeviceRow[]) => (
    <div className="flex flex-col">
      <ClusterHead />
      {items.map((r) => (
        <Row key={r.id} r={r} q={q} open={() => setOpen(r.id)} />
      ))}
    </div>
  );
  return (
    <SettingsPage
      keep="settings-devices"
      title={<ClusterName />}
      action={
        <div className="flex items-center gap-2">
          {shell()?.joinCluster && (
            <Button icon={<Link2 />} onClick={() => void joinWithLink()}>
              Join with a link
            </Button>
          )}
          <Button icon={<Plus />} onClick={() => void openPairSheet()}>
            Connect a device
          </Button>
          {joinedId !== null && (
            <Button icon={<LogOut />} onClick={() => void leaveCluster(joinedId, clusterName)}>
              Leave
            </Button>
          )}
        </div>
      }
    >
      <SetAsideNote />
      <div className="flex items-center gap-2">
        <h2 className="flex-1 text-xs font-medium text-muted">Devices</h2>
        {q.newest || behind || moving ? (
          <Button variant="primary" icon={<Download />} busy={all.isPending || !!moving} onClick={updateAll}>
            {moving || q.newest ? `Update to ${(moving || q.newest).split('+')[0]}` : 'Update all'}
          </Button>
        ) : (
          q.rows.length > 0 && (
            <span className="flex items-center gap-1 text-sm text-success">
              <Check size={14} />
              Latest
            </span>
          )
        )}
      </div>
      {q.loading && <ListLoading rows={3} label="Loading devices" />}
      {q.error && <LoadFailed what="Devices" retry={q.retry} error={q.failure} busy={q.retrying} />}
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
          <Unfold open={showOld}>{list(old)}</Unfold>
        </div>
      )}
      <AllDevices q={q} />
    </SettingsPage>
  );
}

/** The cluster's name, renamed by its owner (setting cluster_name). */
function ClusterName() {
  const name = useSettings().data?.values.cluster_name ?? '';
  const setOne = useSetOne();
  const owner = useHello()?.role === 'owner';
  const rename = async () => {
    const next = (await prompt({ title: 'Rename the cluster', initial: name, submitText: 'Rename' }))?.trim();
    if (!next || next === name) return;
    setOne.setAsync('cluster_name', next).catch((e: unknown) => toastFailed('It was not renamed', e));
  };
  return (
    <span className="flex items-center gap-2">
      {name || 'Cluster'}
      {owner && (
        <IconButton label="Rename the cluster" onClick={() => void rename()}>
          <Pencil size={14} />
        </IconButton>
      )}
    </span>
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
