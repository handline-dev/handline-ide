// One device's page: its state and Run · Pause · Off, then This Mac's sections for the master, or a lent machine's agents and load.
import { useServes } from '@handline/app-data';
import { ArrowRightLeft, BatteryMedium, Check, Ellipsis, Pencil, Plug } from 'lucide-react';
import { useRef } from 'react';
import { SettingsBar } from '#src/settings/SettingsBar.tsx';
import { DeviceAgents } from '#src/settings/DeviceAgents.tsx';
import { DeviceResources } from '#src/settings/DeviceResources.tsx';
import { MachineSections } from '#src/settings/MachineSections.tsx';
import { confirmMakeMaster } from '#src/connection/master.tsx';
import { useCluster } from '#src/connection/clusters.tsx';
import { KIND_ICON, KIND_WORD, OnSwitch, StateWord, askRename, confirmRevoke, refused } from '#src/settings/DeviceControls.tsx';
import { Blockers } from '#src/settings/DeviceNotes.tsx';
import { DeviceUpdate } from '#src/settings/DeviceUpdate.tsx';
import { LendRow } from '#src/settings/SharingLine.tsx';
import { PersonMark } from '#src/settings/MachineItem.tsx';
import { DeviceAccounts, LoginNeeds } from '#src/settings/DeviceAccounts.tsx';
import { canUpdate, isSpare, othersDevice, type DeviceRow, type useDevices } from '#src/settings/data/devices.ts';
import { Button } from '#src/ui/Button.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { Page } from '#src/ui/Page.tsx';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';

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
function LentSections({ row, q }: { row: DeviceRow; q: Devices }) {
  const battery = row.node?.online ? row.node.battery : null;
  const lent = row.node?.lent_week;
  return (
    <>
      <DeviceResources node={row.node} row={row} q={q} />
      {row.node && row.runner && <LendRow row={row} />}
      {lent && (
        <p className="flex items-center gap-2 text-xs text-muted">
          <ArrowRightLeft size={14} />
          Took {lent.runs} heavy {lent.runs === 1 ? 'run' : 'runs'} · {Math.round(lent.minutes)} min this week
        </p>
      )}
      {typeof battery === 'boolean' && (
        <p className="flex items-center gap-2 text-xs text-muted">
          {battery ? <BatteryMedium size={14} /> : <Plug size={14} />}
          {battery ? 'On battery' : 'Plugged in'}
        </p>
      )}
      <DeviceAgents row={row} />
    </>
  );
}

export function DevicePage({ row, q, back }: { row: DeviceRow; q: Devices; back: () => void }) {
  const more = useRef<HTMLButtonElement>(null);
  const Icon = KIND_ICON[row.kind ?? 'desktop'];
  const owner = useServes('device.make_master').served;
  const renames = useServes('device.rename').served;
  const cluster = useCluster();
  const version = row.node?.version?.split('+')[0];
  return (
    <ScrollFade keep={`settings-device-${row.id}`} className="min-h-0 flex-1">
      <Page>
        <div className="flex flex-col gap-6 pb-8 pt-3">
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
                {/* A reason of its version has the Update on its own row below. */}
                {!row.blockers.some((b) => b.kind === 'version') && (
                  <DeviceUpdate row={row} offer={canUpdate(row)}>
                    {canUpdate(row) && (
                      <Button disabled={q.pending !== null} onClick={() => void q.update(row).catch(refused)}>
                        {row.appReady && !row.behind ? `Update to ${row.appReady}` : 'Update'}
                      </Button>
                    )}
                  </DeviceUpdate>
                )}
                {row.runner && othersDevice(row) ? (
                  <span className="flex items-center gap-1 text-sm text-muted">
                    <StateWord row={row} />
                  </span>
                ) : (
                  row.runner && (
                    <label className="flex items-center gap-2 text-sm text-muted">
                      Runs agents
                      <OnSwitch
                        row={row}
                        busy={q.pending !== null}
                        last={row.on === true && q.onCount === 1}
                        setOn={(on) => q.setOn(row, { on })}
                      />
                    </label>
                  )
                )}
                {(row.may.includes('make_main') || row.may.includes('remove')) && (
                  <Menu
                    side="bottom"
                    align="end"
                    trigger={
                      <IconButton ref={more} label={`More for ${row.name}`} className="size-7 rounded-md">
                        <Ellipsis size={16} />
                      </IconButton>
                    }
                  >
                    {row.may.includes('make_main') && (owner || (row.here && cluster)) && (
                      <MenuItem
                        disabled={q.pending !== null || row.state === 'offline' || !row.on}
                        onClick={() => more.current && confirmMakeMaster(more.current, row.name, () => q.makeMaster(row))}
                      >
                        Make main…
                      </MenuItem>
                    )}
                    {row.may.includes('remove') && (
                      <MenuItem
                        danger
                        onClick={() => confirmRevoke({ anchor: more.current, rows: [row], revoke: (id) => q.revoke(id).then(back) })}
                      >
                        Remove…
                      </MenuItem>
                    )}
                  </Menu>
                )}
              </>
            }
          />
          <div className="-mt-4">
            <span className="flex items-center gap-2 text-sm text-muted">
              {row.kind && KIND_WORD[row.kind]}
              {row.master && ' · Main'}
              {version && <span>· {version}</span>}
              {othersDevice(row) && row.person && (
                <>
                  <span>·</span>
                  <PersonMark person={row.person} size={13} />
                </>
              )}
              {isSpare(row) && (
                <span title="Keeps a live board copy" className="rounded-full border border-border px-2 text-xs leading-5">
                  Spare
                </span>
              )}
              {/* The switch says On or Off; only a state it cannot show is written. */}
              {(row.state === 'offline' || row.state === 'starting') && !appHere(row) && (
                <>
                  <span>·</span>
                  <StateWord row={row} />
                </>
              )}
            </span>
          </div>
          {appHere(row) && <ServiceLines row={row} />}
          <Blockers row={row} q={q} />
          <LoginNeeds row={row} />
          <DeviceAccounts row={row} />
          {row.master && <MachineSections row={row} q={q} />}
          {!row.master && row.runner && <LentSections row={row} q={q} />}
        </div>
      </Page>
    </ScrollFade>
  );
}
