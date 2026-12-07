// The status bar's bottom-left: this device and its state; a click opens the device list, with the clusters this Mac joined below it.
import { Laptop, Layers, MoreHorizontal, Network, TriangleAlert } from 'lucide-react';
import { useState, type RefObject } from 'react';
import { InCluster, useClusterName, useJoined, useOnline, type Joined } from '#src/connection/clusters.tsx';
import { useDevices, useStartsHeld } from '#src/settings/data/devices.ts';
import { openSettings } from '#src/settings/open.ts';
import { shell } from '#src/shell.ts';
import { DeviceList } from '#src/sidebar/DeviceList.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { confirm } from '#src/ui/modal.tsx';
import { Popover } from '#src/ui/Popover.tsx';

/** `host` is this device's name; `dot` the status dot's colour while work can start here. */
export function ClusterButton({
  host,
  dot,
  bar,
  title,
}: {
  host: string;
  dot: string;
  bar: RefObject<HTMLDivElement | null>;
  title?: string;
}) {
  const joined = useJoined();
  const held = useStartsHeld();
  const here = useDevices().rows.find((r) => r.here);
  const [open, setOpen] = useState(false);
  const name = here?.name ?? host;
  // Only nothing able to start anywhere is a warning; this Mac set Off while another works is just its name.
  const resting = !held && here?.on === false;
  const chip = (
    <button type="button" title={title} className="flex min-w-0 items-center gap-2 text-left hover:text-fg">
      <span
        aria-label={held ? 'off' : undefined}
        className={`size-2 shrink-0 rounded-full ${held ? 'bg-warning' : resting ? 'bg-muted' : dot}`}
      />
      {held ? <Layers size={14} className="shrink-0" /> : <Laptop size={14} className="shrink-0" />}
      <span className="truncate">{held ? 'All devices off' : name}</span>
      {joined.length > 0 && (
        <span className="flex shrink-0 items-center gap-1" aria-label={`${joined.length} joined`}>
          <Network size={12} />
          {joined.length}
        </span>
      )}
    </button>
  );
  return (
    <Popover side="top" align="start" corner={bar} open={open} onOpenChange={setOpen} trigger={chip}>
      <DeviceList close={() => setOpen(false)} />
      {joined.length > 0 && (
        <div className="mt-1 flex flex-col gap-0.5 border-t border-border pt-1">
          {joined.map((j) => (
            <InCluster key={j.id} id={j.id}>
              <JoinedRow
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

function JoinedRow({ cluster, open }: { cluster: Joined; open: () => void }) {
  const said = useClusterName();
  const name = said?.name || cluster.name;
  const on = useOnline(cluster);
  const Icon = !on ? TriangleAlert : (said?.machines ?? 1) > 1 ? Network : Laptop;
  return (
    <div className="group flex h-8 items-center gap-2 rounded-md px-2 text-sm hover:bg-hover/30">
      <Icon size={14} className={`shrink-0 ${on ? 'text-muted' : 'text-warning'}`} />
      <button type="button" onClick={open} className={`min-w-0 flex-1 truncate text-left ${on ? 'text-fg' : 'text-muted'}`}>
        {on ? name : `${name} · offline`}
      </button>
      <Menu
        side="bottom"
        align="start"
        trigger={
          <button type="button" aria-label={`${name}: more`} className="rounded text-muted hover:text-fg">
            <MoreHorizontal size={14} />
          </button>
        }
      >
        <MenuItem danger onClick={() => void leave(cluster.id, name)}>
          Leave
        </MenuItem>
      </Menu>
    </div>
  );
}

const leave = (id: string, name: string) =>
  confirm({
    title: `Leave ${name}?`,
    message: `This Mac stops showing ${name}'s work and running its agents.`,
    confirmText: 'Leave',
    danger: true,
    run: async () => {
      const r = await shell()?.leaveCluster?.(id);
      if (r && !r.ok) throw new Error(r.message);
    },
  });
