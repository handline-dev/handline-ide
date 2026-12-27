// The status bar's bottom-left: this device and its state; a click opens the device list, with the clusters this Mac joined below it.
import { Laptop, Layers, MoreHorizontal, Network, Power, TriangleAlert } from 'lucide-react';
import { useRef, useState, type RefObject } from 'react';
import { InCluster, useClusterName, useJoined, useOnline, useOwnJoined, type Joined } from '#src/connection/clusters.tsx';
import { useAlone, useDevices, useHold, useStartsHeld } from '#src/settings/data/devices.ts';
import { openSettings } from '#src/settings/open.ts';
import { DeviceList } from '#src/sidebar/DeviceList.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { leaveCluster as leave } from '#src/connection/join.tsx';
import { Popover } from '#src/ui/Popover.tsx';
import { Button } from '#src/ui/Button.tsx';
import { refused } from '#src/settings/DeviceControls.tsx';

/** `host` is this device's name; `dot` the status dot's colour while work can start here. */
export function ClusterButton({ host, dot, bar }: { host: string; dot: string; bar: RefObject<HTMLDivElement | null> }) {
  const joined = useJoined();
  const alone = useAlone();
  const held = useStartsHeld();
  const hold = useHold();
  const here = useDevices().rows.find((r) => r.here);
  const [open, setOpen] = useState(false);
  const name = here?.name ?? host;
  const inOwn = useOwnJoined(); // the board shown is the cluster this Mac's own home joined: it is left from here too
  // Only nothing able to start anywhere is a warning; this Mac set Off while another works is just its name.
  const resting = !held && here?.on === false;
  const chip = (
    <button type="button" className="flex w-44 shrink-0 items-center gap-2 text-left hover:text-fg">
      <span
        aria-label={held ? 'off' : undefined}
        className={`size-2 shrink-0 rounded-full ${held ? 'bg-warning' : resting ? 'bg-muted' : dot}`}
      />
      {held ? <Layers size={14} className="shrink-0" /> : <Laptop size={14} className="shrink-0" />}
      <span className="min-w-0 flex-1 truncate" title={held ? 'All devices off · nothing starts' : undefined}>
        {held ? 'All devices off' : name}
      </span>
      {joined.length > 0 && (
        <span className="flex shrink-0 items-center gap-1" aria-label={`${joined.length} joined`}>
          <Network size={12} />
          {joined.length}
        </span>
      )}
    </button>
  );
  if (alone) return null;
  return (
    <Popover side="top" align="start" corner={bar} open={open} onOpenChange={setOpen} trigger={chip}>
      {held && (
        <div className="mb-1 flex w-88 flex-col gap-2 border-b border-border px-2 pb-2 text-sm">
          <span className="flex items-center gap-2 font-medium text-fg">
            <Layers size={14} />
            All devices off
          </span>
          {/* eslint-disable-next-line handline/copy -- the approved words */}
          <span className="text-muted">No device of yours is on, so no agent can start. Turn one on to let them work.</span>
          <div className="flex justify-end">
            <Button size="sm" variant="primary" icon={<Power />} onClick={() => void hold(false).catch(refused)}>
              Turn on this Mac
            </Button>
          </div>
        </div>
      )}
      <DeviceList close={() => setOpen(false)} />
      {(inOwn || joined.length > 0) && (
        <div className="mt-1 flex flex-col gap-0.5 border-t border-border pt-1">
          {inOwn && (
            <JoinedRow
              id=""
              open={() => {
                setOpen(false);
                openSettings({ section: 'devices' });
              }}
            />
          )}
          {joined.map((j) => (
            <InCluster key={j.id} id={j.id}>
              <JoinedRow
                id={j.id}
                cluster={j}
                open={() => {
                  setOpen(false);
                  openSettings({ section: 'devices', cluster: j.id });
                }}
              />
            </InCluster>
          ))}
        </div>
      )}
    </Popover>
  );
}

/** A cluster this Mac joined: `id` '' for the one its own home joined, whose board this is. */
function JoinedRow({ id, cluster, open }: { id: string; cluster?: Joined; open: () => void }) {
  const said = useClusterName();
  const name = said?.name || cluster?.name || '';
  const on = useOnline(cluster);
  const more = useRef<HTMLButtonElement>(null);
  const Icon = !on ? TriangleAlert : (said?.machines ?? 1) > 1 ? Network : Laptop;
  return (
    <div className="group flex h-8 items-center gap-2 rounded-md px-2 text-sm hover:bg-hover/30">
      <Icon size={14} className={`shrink-0 ${on ? 'text-muted' : 'text-warning-text'}`} />
      <button type="button" onClick={open} className={`min-w-0 flex-1 truncate text-left ${on ? 'text-fg' : 'text-muted'}`}>
        {on ? name : `${name} · offline`}
      </button>
      <Menu
        side="bottom"
        align="start"
        trigger={
          <button ref={more} type="button" aria-label={`${name}: more`} className="rounded text-muted hover:text-fg">
            <MoreHorizontal size={14} />
          </button>
        }
      >
        <MenuItem danger onClick={() => more.current && void leave(more.current, id, name)}>
          Leave
        </MenuItem>
      </Menu>
    </div>
  );
}
