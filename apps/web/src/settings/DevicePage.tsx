// One device's page: its state and Run · Pause · Off, then This Mac's sections for the master, or a lent machine's agents and load.
import { useNameOf, useServes } from '@handline/app-data';
import { BatteryMedium, Ellipsis, Pencil, Plug, TriangleAlert } from 'lucide-react';
import { SettingsBar } from '#src/settings/SettingsBar.tsx';
import { DeviceAgents } from '#src/settings/DeviceAgents.tsx';
import { DeviceResources } from '#src/settings/DeviceResources.tsx';
import { MachineSections } from '#src/settings/MachineSections.tsx';
import { confirmMakeMaster } from '#src/connection/master.tsx';
import { useCluster } from '#src/connection/clusters.tsx';
import { KIND_ICON, KIND_WORD, OnSwitch, StateWord, askRename, confirmRevoke, refused } from '#src/settings/DeviceControls.tsx';
import { Block } from '#src/settings/Meter.tsx';
import { Blockers } from '#src/settings/DeviceNotes.tsx';
import { canUpdate, type DeviceRow, type useDevices } from '#src/settings/data/devices.ts';
import { Button } from '#src/ui/Button.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { Page } from '#src/ui/Page.tsx';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';

type Devices = ReturnType<typeof useDevices>;

/** A lent machine's load and agents, and those that cannot start there. */
function LentSections({ row }: { row: DeviceRow }) {
  const nameOf = useNameOf();
  const battery = row.node?.online ? row.node.battery : null;
  return (
    <>
      <DeviceResources load={row.load} />
      {typeof battery === 'boolean' && (
        <p className="flex items-center gap-2 text-xs text-muted">
          {battery ? <BatteryMedium size={14} /> : <Plug size={14} />}
          {battery ? 'On battery' : 'Plugged in'}
        </p>
      )}
      <DeviceAgents row={row} />
      {row.lacks.length > 0 && (
        <Block title="Cannot start here now">
          {row.lacks.map((l) => (
            <div key={l.agent} className="flex items-center gap-2 text-sm">
              <TriangleAlert size={14} className="text-warning" />
              <span>{nameOf(l.agent)}</span>
              <span className="text-muted">{l.why}</span>
            </div>
          ))}
        </Block>
      )}
    </>
  );
}

export function DevicePage({ row, q, back }: { row: DeviceRow; q: Devices; back: () => void }) {
  const Icon = KIND_ICON[row.kind ?? 'desktop'];
  const owner = useServes('device.make_master').served;
  const renames = useServes('device.rename').served;
  const cluster = useCluster();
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
                {canUpdate(row) && (
                  <Button
                    busy={q.pending === `update:${row.id}`}
                    disabled={q.pending !== null}
                    onClick={() => void q.update(row).catch(refused)}
                  >
                    {row.appReady && !row.behind ? `Update to ${row.appReady}` : 'Update'}
                  </Button>
                )}
                {row.runner && (
                  <label className="flex items-center gap-2 text-sm text-muted">
                    Runs agents
                    <OnSwitch
                      row={row}
                      busy={q.pending !== null}
                      last={row.on === true && q.onCount === 1}
                      setOn={(on) => q.setOn(row, { on })}
                    />
                  </label>
                )}
                {!row.master && (
                  <Menu
                    side="bottom"
                    align="end"
                    trigger={
                      <IconButton label={`More for ${row.name}`} className="size-7 rounded-md">
                        <Ellipsis size={16} />
                      </IconButton>
                    }
                  >
                    {row.runner && row.mine && (owner || (row.here && cluster)) && (
                      <MenuItem
                        disabled={q.pending !== null || row.state === 'offline' || !row.on}
                        onClick={() => confirmMakeMaster(row.name, () => q.makeMaster(row))}
                      >
                        Make master…
                      </MenuItem>
                    )}
                    <MenuItem danger onClick={() => confirmRevoke([row], (id) => q.revoke(id).then(back))}>
                      Remove…
                    </MenuItem>
                  </Menu>
                )}
              </>
            }
          />
          <div className="-mt-4">
            <span className="flex items-center gap-2 text-sm text-muted">
              {row.kind && KIND_WORD[row.kind]}
              {row.master && ' · Master'}
              {/* The switch says On or Off; only a state it cannot show is written. */}
              {(row.state === 'offline' || row.state === 'starting') && (
                <>
                  <span>·</span>
                  <StateWord row={row} />
                </>
              )}
            </span>
          </div>
          <Blockers row={row} />
          {row.master && <MachineSections row={row} />}
          {!row.master && row.runner && <LentSections row={row} />}
        </div>
      </Page>
    </ScrollFade>
  );
}
