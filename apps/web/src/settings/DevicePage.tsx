// One device's page: its name and state, then This Mac's sections for the master, or a lent machine's agents and load.
import { useNameOf, useServes } from '@handline/app-data';
import { useStore } from '@handline/app-react';
import { BatteryMedium, Check, Ellipsis, Pencil, Plug } from 'lucide-react';
import { useRef } from 'react';
import { SettingsBar } from '#src/settings/SettingsBar.tsx';
import { DeviceAgents } from '#src/settings/DeviceAgents.tsx';
import { DeviceResources } from '#src/settings/DeviceResources.tsx';
import { MachineSections } from '#src/settings/MachineSections.tsx';
import { KIND_ICON, KIND_WORD, StateWord, askRename, confirmRevoke, refused } from '#src/settings/DeviceControls.tsx';
import { Blockers } from '#src/settings/DeviceNotes.tsx';
import { CopyLink } from '#src/settings/DataPanels.tsx';
import { DeviceFailedCard } from '#src/settings/DeviceResult.tsx';
import { useDeviceUpdating } from '#src/settings/DeviceUpdate.tsx';
import { UpdateRing } from '#src/ui/UpdateProgress.tsx';
import { SharedMark } from '#src/settings/SharedMark.tsx';
import { ShareRow } from '#src/settings/ShareRow.tsx';
import { CellularRow } from '#src/settings/CellularRow.tsx';
import { PersonMark } from '#src/settings/MachineItem.tsx';
import { DeviceAccounts, LoginNeeds } from '#src/settings/DeviceAccounts.tsx';
import { canUpdate, othersDevice, type DeviceRow, type useDevices } from '#src/settings/data/devices.ts';
import { Button } from '#src/ui/Button.tsx';
import { Appearing } from '#src/ui/Grow.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { SlowCard } from '#src/settings/SlowCard.tsx';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';
import { useDeviceSelection, type DeviceSelection } from '#src/settings/DeviceSelection.tsx';
import { selectionRoom, WithSelectionBar } from '#src/ui/SelectionBar.tsx';

type Devices = ReturnType<typeof useDevices>;

/** This device's app works but its background service does not beat: the app is a client of the main, the service is what runs agents. */
const appHere = (row: DeviceRow) => row.here && row.state === 'offline';

/** The two true things on this device: the app is connected, the background service is offline since when. */
function ServiceLines({ row }: { row: DeviceRow }) {
  return (
    <div className="-mt-2 flex flex-col text-sm">
      <div className="flex items-center justify-between border-y border-border py-2">
        This app
        <span className="flex items-center gap-1.5 text-muted">
          <Check size={14} /> Connected
        </span>
      </div>
      <div className="flex items-center justify-between border-b border-border py-2">
        Background service
        <StateWord row={row} />
      </div>
    </div>
  );
}

/** A lent machine's load and agents. */
function LentSections({ row, q, lit, selection }: { row: DeviceRow; q: Devices; lit?: string; selection: DeviceSelection }) {
  const battery = row.node?.online ? row.node.battery : null;
  return (
    <>
      <DeviceResources node={row.node} row={row} q={q} />
      {row.node && row.runner && (
        <div className="divide-y divide-border rounded-xl border border-border bg-bg">
          <ShareRow row={row} />
          {row.node.cellular_limit !== undefined && row.kind === 'mac' && <CellularRow row={row} lit={lit} />}
        </div>
      )}
      <Appearing gap={6}>
        {typeof battery === 'boolean' && (
          <p className="flex items-center gap-2 text-xs text-muted">
            {battery ? <BatteryMedium size={14} /> : <Plug size={14} />}
            {battery ? 'On battery' : 'Plugged in'}
          </p>
        )}
      </Appearing>
      <DeviceAgents row={row} selection={selection} />
    </>
  );
}

export function DevicePage({ row, q, back, lit }: { row: DeviceRow; q: Devices; back: () => void; lit?: string }) {
  const nameOf = useNameOf();
  const selection = useDeviceSelection(row.node?.agents?.keys ?? [], row.node?.id ?? '', nameOf);
  const more = useRef<HTMLButtonElement>(null);
  const store = useStore();
  const Icon = KIND_ICON[row.kind ?? 'desktop'];
  const renames = useServes('device.rename').served;
  const update = useDeviceUpdating(row);
  // While it updates, the version it comes from: the app's, which the background service may be ahead of.
  const version = ((update.on && row.node?.app?.version) || row.node?.version)?.split('+')[0];
  return (
    <WithSelectionBar
      className="flex-1"
      count={selection.picked.length}
      onClear={selection.done}
      onDone={selection.done}
      actions={selection.menu}
    >
      <SettingsPage
        keep={`settings-device-${row.id}`}
        room={selectionRoom(selection.picked.length)}
        bar={
          <SettingsBar
            title={row.name}
            icon={<Icon size={16} className="shrink-0 text-muted" />}
            rename={
              renames &&
              q.canRename(row) && (
                <IconButton
                  label={`Rename ${row.name}`}
                  className="size-7 rounded-md"
                  onClick={() => void askRename(row, (name) => q.rename(row, name))}
                >
                  <Pencil size={14} />
                </IconButton>
              )
            }
            back={back}
            backTo="Devices"
            end={
              <>
                {update.on && (
                  <span className="mr-3 text-sm text-muted">
                    <UpdateRing share={update.share} />
                  </span>
                )}
                {/* A reason of its version has the Update on its own row below. */}
                {!update.on && canUpdate(row) && !row.blockers.some((b) => b.kind === 'version') && (
                  <Button disabled={q.pending !== null} onClick={() => void q.update(row).catch(refused)}>
                    {row.appReady && !row.behind ? `Update to ${row.appReady}` : 'Update'}
                  </Button>
                )}
                {row.may.includes('remove') && (
                  <Menu
                    side="bottom"
                    align="end"
                    trigger={
                      <IconButton ref={more} label={`More for ${row.name}`} className="size-7 rounded-md">
                        <Ellipsis size={16} />
                      </IconButton>
                    }
                  >
                    <MenuItem
                      danger
                      onClick={() => confirmRevoke({ anchor: more.current, rows: [row], revoke: (id) => q.revoke(id).then(back), store })}
                    >
                      Remove…
                    </MenuItem>
                  </Menu>
                )}
              </>
            }
          />
        }
        about={
          <span className="-mt-4 flex items-center gap-2 text-sm text-muted">
            {row.kind && KIND_WORD[row.kind]}
            {version && <span>· {version}</span>}
            <SharedMark node={row.node?.id} before={<span>·</span>} />
            {othersDevice(row) && row.person && (
              <>
                <span>·</span>
                <PersonMark person={row.person} size={13} />
              </>
            )}
            <CopyLink node={row.node?.id} />
            {(row.state === 'offline' || row.state === 'starting') && !appHere(row) && (
              <>
                <span>·</span>
                <StateWord row={row} />
              </>
            )}
          </span>
        }
      >
        <DeviceFailedCard row={row} q={q} />
        <Appearing gap={6}>{appHere(row) && <ServiceLines row={row} />}</Appearing>
        {row.master && <SlowCard />}
        <Blockers row={row} q={q} />
        <LoginNeeds row={row} />
        <DeviceAccounts row={row} />
        {row.master && (
          <>
            {row.node && (
              <div className="divide-y divide-border rounded-xl border border-border bg-bg">
                <ShareRow row={row} />
              </div>
            )}
            <MachineSections row={row} q={q} selection={selection} />
          </>
        )}
        {!row.master && row.runner && <LentSections row={row} q={q} lit={lit} selection={selection} />}
      </SettingsPage>
    </WithSelectionBar>
  );
}
