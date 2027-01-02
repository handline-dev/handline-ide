// The status bar's bottom-left: this device and its state; a click opens the device list, with the clusters this Mac joined below it.
import { Laptop, MoreHorizontal, Network, TriangleAlert } from 'lucide-react';
import { useRef, useState, type RefObject } from 'react';
import { InCluster, useClusterName, useJoined, useOnline, useOwnJoined, type Joined } from '#src/connection/clusters.tsx';
import { useDevices } from '#src/settings/data/devices.ts';
import { openSettings } from '#src/settings/open.ts';
import { SharedMark } from '#src/settings/SharedMark.tsx';
import { DeviceList } from '#src/sidebar/DeviceList.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { leaveCluster as leave } from '#src/connection/join.tsx';
import { Popover } from '#src/ui/Popover.tsx';

/** `host` is this device's name; `dot` the status dot's colour. */
export function ClusterButton({ host, dot, bar }: { host: string; dot: string; bar: RefObject<HTMLDivElement | null> }) {
  const joined = useJoined();
  const here = useDevices().rows.find((r) => r.here);
  const [open, setOpen] = useState(false);
  const name = here?.name ?? host;
  const button = useRef<HTMLButtonElement>(null);
  const inOwn = useOwnJoined(); // the board shown is the cluster this Mac's own home joined: it is left from here too
  const chip = (
    <button
      ref={button}
      type="button"
      title={name}
      aria-label={joined.length > 0 ? `${name}, ${joined.length} joined` : name}
      className={`flex max-w-28 items-center gap-2 text-left hover:text-fg @[38.5rem]:w-44 @[38.5rem]:max-w-44 @[38.5rem]:shrink-0 ${joined.length > 0 ? 'min-w-18' : 'min-w-9.5'}`}
    >
      <span className={`size-2 shrink-0 rounded-full ${dot}`} />
      <Laptop size={14} className="shrink-0" />
      <span className="flex min-w-0 flex-1 items-center gap-2">
        <span className="truncate">{name}</span>
        <SharedMark node={here?.node?.id} iconOnly />
      </span>
      {joined.length > 0 && (
        <span className="flex shrink-0 items-center gap-1">
          <Network size={12} />
          {joined.length}
        </span>
      )}
    </button>
  );
  return (
    <Popover side="top" align="start" corner={bar} open={open} onOpenChange={setOpen} trigger={chip}>
      <DeviceList close={() => setOpen(false)} chip={() => button.current} />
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
