// Settings > Devices: the cluster's name, then every device in one list with its owner, load and version (ClusterList), this Mac first;
// a row opens its page. Sharing is the line at the bottom.
import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { Unfold } from '#src/ui/Grow.tsx';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { usePending, useServes, useSettings } from '@handline/app-data';
import { useHello } from '@handline/app-react';
import { ClusterHead, ClusterRow } from '#src/settings/ClusterList.tsx';
import { useSetOne } from '#src/settings/data/setOne.ts';
import { prompt } from '#src/ui/modal.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { ListLoading, Spinner } from '#src/ui/Loading.tsx';
import { blocksTurnOn } from '@handline/app-core/devices';
import { Check, ChevronRight, Download, Link2, LogOut, Pencil, Plus } from 'lucide-react';
import { useState } from 'react';
import { DevicePage } from '#src/settings/DevicePage.tsx';
import { askRename, confirmOff, confirmRevoke, refused } from '#src/settings/DeviceControls.tsx';
import { PairingFailed } from '#src/settings/PairingFailed.tsx';
import { SharingLine } from '#src/settings/SharingLine.tsx';
import { openPairSheet } from '#src/settings/PairSheet.tsx';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';
import { joinWithLink, leaveCluster } from '#src/connection/join.tsx';
import { shell } from '#src/shell.ts';
import { useCluster, useClusterName, useOwnJoined } from '#src/connection/clusters.tsx';
import { useLitDevice } from '#src/settings/data/litDevice.ts';
import { type ClusterUpdateStep, type UpdateMachine, useClusterUpdate } from '#src/settings/data/clusterUpdate.ts';
import { wholeLabel } from '#src/sidebar/UpdateSteps.tsx';
import { afterMain, hasUpdate, MASTER, useAlone, useDevices, type DeviceRow } from '#src/settings/data/devices.ts';
import { Button } from '#src/ui/Button.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { ContextMenu, MenuItem, MenuSeparator } from '#src/ui/Menu.tsx';

type Devices = ReturnType<typeof useDevices>;

function RowMenu({ r, q, open }: { r: DeviceRow; q: Devices; open: () => void }) {
  const renames = useServes('device.rename').served && q.canRename(r);
  return (
    <>
      <MenuItem onClick={open}>Open</MenuItem>
      {renames && <MenuItem onClick={() => void askRename(r, (name) => q.rename(r, name))}>Rename…</MenuItem>}
      {r.runner && r.may.includes('switch') && (
        <>
          <MenuSeparator />
          {r.on ? (
            <MenuItem
              onClick={() => confirmOff({ anchor: null, name: r.name, last: q.onCount === 1, run: () => q.setOn(r, { on: false }) })}
            >
              Turn off
            </MenuItem>
          ) : (
            <MenuItem disabled={blocksTurnOn(r.blockers)} onClick={() => void q.setOn(r, { on: true }).catch(refused)}>
              Turn on
            </MenuItem>
          )}
        </>
      )}
      {r.may.includes('remove') && (
        <>
          <MenuSeparator />
          <MenuItem danger onClick={() => confirmRevoke({ anchor: null, rows: [r], revoke: q.revoke })}>
            Remove…
          </MenuItem>
        </>
      )}
    </>
  );
}

function Row({ r, q, open, machine }: { r: DeviceRow; q: Devices; open: () => void; machine?: UpdateMachine }) {
  const lit = useLitDevice({ id: r.id, here: r.here });
  const busy = [`on:${r.id}`, `revoke:${r.id}`].includes(q.pending ?? '');
  return (
    <ContextMenu items={<RowMenu r={r} q={q} open={open} />}>
      <ClusterRow
        r={r}
        open={open}
        busy={busy}
        updating={q.pending === `update:${r.id}`}
        afterMain={afterMain(r, q.rows)}
        lit={lit}
        machine={machine}
        update={() => q.update(r)}
      />
    </ContextMenu>
  );
}

/** Updates every machine the owner may update that has an update. While any machine updates it shows the whole update, the machines done of
 * all with its fill, and cannot be pressed. */
function UpdateAll({ q, step }: { q: Devices; step: ClusterUpdateStep | undefined }) {
  const [busy, setBusy] = useState(false);
  const run = async () => {
    setBusy(true);
    try {
      await Promise.allSettled(q.updatable.map((r) => q.update(r)));
    } finally {
      setBusy(false);
    }
  };
  return (
    <Button icon={step ? <Spinner /> : <Download />} busy={busy || !!step} progress={step?.fraction} onClick={() => void run()}>
      {step ? (
        <span className="tabular-nums">{step.total > 1 ? `Updating ${step.done}/${step.total}` : wholeLabel(step, step.fraction)}</span>
      ) : (
        'Update all'
      )}
    </Button>
  );
}

/** The list, or one device's page: `open` is that device, by its id or its node id, '' for the list. */
export function DevicesTab({ open, setOpen, close }: { open: string; setOpen: (device: string) => void; close: () => void }) {
  const q = useDevices();
  const alone = useAlone();
  const [showOld, setShowOld] = useState(false);
  const keep = useKeepPlace(showOld);
  const cluster = useCluster();
  const ownJoined = useOwnJoined();
  const clusterName = useClusterName()?.name ?? '';
  const owner = useHello()?.role === 'owner';
  const step = useClusterUpdate();
  const page = open ? q.rows.find((r) => r.id === open || r.node?.id === open || (open === MASTER && r.master)) : undefined;
  if (page) return <DevicePage row={page} q={q} back={close} />;
  const recent = q.rows.filter((r) => !r.stale);
  // A cluster this Mac joined (another's, or the one its own home joined) is left from here too.
  const joinedId = cluster || (ownJoined ? '' : null);
  const old = q.rows.filter((r) => r.stale);
  const removable = old.filter((r) => r.may.includes('remove'));
  const behind = q.rows.some((r) => r.online && hasUpdate(r));
  const row = (r: DeviceRow) => (
    <Row key={r.id} r={r} q={q} open={() => setOpen(r.id)} machine={step?.machines.find((m) => m.id === r.id)} />
  );
  const list = (items: DeviceRow[]) => (
    <div className="@container flex flex-col overflow-hidden rounded-xl border border-border bg-bg">
      <ClusterHead />
      {items.map(row)}
    </div>
  );
  return (
    <SettingsPage
      keep="settings-devices"
      title={alone ? 'Devices' : <ClusterName />}
      action={
        <div className="flex items-center gap-2">
          {joinedId !== null && (
            <Button icon={<LogOut />} onClick={(e) => void leaveCluster(e.currentTarget, joinedId, clusterName)}>
              Leave
            </Button>
          )}
          {!alone && shell()?.joinCluster && (
            <Button icon={<Link2 />} onClick={() => void joinWithLink()}>
              Join a cluster
            </Button>
          )}
          <Button variant="primary" icon={<Plus />} onClick={() => void openPairSheet()}>
            Connect a device
          </Button>
        </div>
      }
    >
      <div className="flex min-h-8 items-center justify-end gap-2">
        <PairingFailed />
        {(q.updatable.length > 0 || step) && owner ? (
          <UpdateAll q={q} step={step} />
        ) : (
          !q.newest &&
          !behind &&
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
      <div className="@container">{list(recent)}</div>
      {old.length > 0 && (
        <div className="flex flex-col gap-2">
          <div className="flex items-center gap-3 px-1 text-sm">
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
            {removable.length > 0 && (
              <Button
                disabled={q.pending !== null}
                onClick={(e) => confirmRevoke({ anchor: e.currentTarget, rows: removable, revoke: q.revoke })}
              >
                Remove all {removable.length}
              </Button>
            )}
          </div>
          <Unfold open={showOld}>{list(old)}</Unfold>
        </div>
      )}
      <SharingLine />
    </SettingsPage>
  );
}

/** The cluster's name, renamed by its owner (setting cluster_name). */
function ClusterName() {
  const said = useClusterName()?.name ?? '';
  const name = useSettings().data?.values.cluster_name || said;
  const setOne = useSetOne();
  const owner = useHello()?.role === 'owner';
  const renaming = usePending('setting.set').some((p) => p.key === 'cluster_name');
  const rename = async () => {
    const next = (await prompt({ title: 'Rename the team', initial: name, submitText: 'Rename' }))?.trim();
    if (!next || next === name) return;
    await setOne.setAsync('cluster_name', next).catch((e: unknown) => toastFailed('It was not renamed', e));
  };
  return (
    <span className="flex items-center gap-2">
      {name}
      {owner && (
        <IconButton label="Rename the team" busy={renaming} onClick={() => void rename()}>
          <Pencil size={14} />
        </IconButton>
      )}
    </span>
  );
}
