import { hotTone } from '#src/settings/ClusterList.tsx';
// One device's page: its state and Run · Pause · Off, then This Mac's sections for the master, or a lent machine's agents and load.
import { useNameOf, useServes } from '@handline/app-data';
import { bytesText } from '@handline/app-core/devices';
import { BatteryMedium, Bot, Cpu, Ellipsis, MemoryStick, Pencil, Plug, TriangleAlert } from 'lucide-react';
import { SettingsBar } from '#src/settings/SettingsBar.tsx';
import { MachineSections } from '#src/settings/MachineSections.tsx';
import { confirmMakeMaster } from '#src/connection/master.tsx';
import { useCluster } from '#src/connection/clusters.tsx';
import { KIND_ICON, KIND_WORD, OnSwitch, StateWord, askRename, confirmRevoke, refused } from '#src/settings/DeviceControls.tsx';
import { Block } from '#src/settings/Meter.tsx';
import { Blockers, WorkspacesHere } from '#src/settings/DeviceNotes.tsx';
import { Bar } from '#src/ui/Meter.tsx';
import { canUpdate, type DeviceRow, type useDevices } from '#src/settings/data/devices.ts';
import { Button } from '#src/ui/Button.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { Page } from '#src/ui/Page.tsx';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';

/** The agents with a session on the machine now: the ones its Cluster row counts. */
function AgentsHere({ row }: { row: DeviceRow }) {
  const nameOf = useNameOf();
  const here = row.load?.agents?.keys ?? [];
  return (
    <Block title="Agents here">
      {here.length === 0 && <p className="text-sm text-muted">No agents</p>}
      {here.map((a) => (
        <div key={a} className="flex items-center gap-2 text-sm">
          <Bot size={14} className="text-muted" />
          {nameOf(a)}
        </div>
      ))}
      {row.lacks.length > 0 && (
        <div className="flex flex-col gap-1 border-t border-border pt-3">
          <p className="text-xs text-muted">Cannot start here now</p>
          {row.lacks.map((l) => (
            <div key={l.agent} className="flex items-center gap-2 text-sm">
              <TriangleAlert size={14} className="text-warning" />
              <span>{nameOf(l.agent)}</span>
              <span className="text-muted">{l.why}</span>
            </div>
          ))}
        </div>
      )}
    </Block>
  );
}

type Devices = ReturnType<typeof useDevices>;

/** A lent machine's CPU and memory: the reading its Cluster row shows. */
function Resources({ row }: { row: DeviceRow }) {
  const cpu = row.load?.cpu ?? null;
  const mem = row.load?.mem ?? null;
  const cores = row.load?.cores;
  const ram = row.load?.ramTotal;
  return (
    <Block title="Resources">
      {cpu !== null || mem !== null ? (
        <>
          {cpu !== null && (
            <div className="flex items-center gap-3 text-sm" data-resource="CPU">
              <Cpu size={16} className="text-muted" />
              <span className="w-16 shrink-0">CPU</span>
              <Bar pct={Math.min(100, cpu)} tone={hotTone(cpu)} />
              <span className="w-48 shrink-0 text-right tabular-nums">
                {cpu}% busy {cores ? <span className="text-muted">· {cores} cores</span> : null}
              </span>
            </div>
          )}
          {mem !== null && (
            <div className="flex items-center gap-3 text-sm" data-resource="Memory">
              <MemoryStick size={16} className="text-muted" />
              <span className="w-16 shrink-0">Memory</span>
              <Bar pct={mem} tone={hotTone(mem)} />
              <span className="w-48 shrink-0 text-right tabular-nums">
                {mem}% used {ram ? <span className="text-muted">of {bytesText(ram)}</span> : null}
              </span>
            </div>
          )}
          {row.node?.battery !== null && row.node?.battery !== undefined && (
            <p className="flex items-center gap-2 text-xs text-muted">
              {row.node.battery ? <BatteryMedium size={14} /> : <Plug size={14} />}
              {row.node.battery ? 'On battery' : 'Plugged in'}
            </p>
          )}
        </>
      ) : (
        <p className="text-sm text-muted">Not seen yet</p>
      )}
    </Block>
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
        <div className="flex flex-col gap-4 pb-8 pt-3">
          <SettingsBar
            title={row.name}
            icon={<Icon size={16} className="shrink-0 text-muted" />}
            back={back}
            backTo="Devices"
            end={
              <>
                {renames && q.canRename(row) && (
                  <IconButton
                    label={`Rename ${row.name}`}
                    className="size-7 rounded-md"
                    onClick={() => void askRename(row, (name) => q.rename(row, name))}
                  >
                    <Pencil size={14} />
                  </IconButton>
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
          <div className="flex items-center gap-3">
            <span className="flex shrink-0 items-center gap-2 text-sm text-muted">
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
            <span className="flex-1" />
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
              <OnSwitch
                row={row}
                busy={q.pending !== null}
                last={row.on === true && q.onCount === 1}
                setOn={(on) => q.setOn(row, { on })}
              />
            )}
          </div>
          <Blockers row={row} />
          <WorkspacesHere row={row} />
          {row.master && <MachineSections load={row.load} />}
          {!row.master && row.runner && (
            <>
              <AgentsHere row={row} />
              <Resources row={row} />
            </>
          )}
        </div>
      </Page>
    </ScrollFade>
  );
}
