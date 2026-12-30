/* eslint-disable handline/copy -- the owner-approved words of the Data page */
// The two things Settings > Data does under the tasks and chats: move them off the Mac that keeps them, and share a device so there
// is a copy. Each opens a menu of devices, and the choice asks in a centre window.
import { useRead } from '@handline/app-data';
import { ArrowLeftRight, Plus } from 'lucide-react';
import { askMove } from '#src/settings/MoveWindow.tsx';
import { askShare } from '#src/settings/ShareWindow.tsx';
import type { Copy } from '#src/settings/data/dataStatus.ts';
import { useDevices, type DeviceRow } from '#src/settings/data/devices.ts';
import { Button } from '#src/ui/Button.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';

const sharedOf = (rows: DeviceRow[]) => rows.filter((r) => !r.master && r.node?.shared);

/** Why the data cannot move to `row` now; undefined when it can. */
function whyNot(row: DeviceRow, chats: Copy[]): string | undefined {
  if (chats.find((c) => c.node === row.node?.id)?.update_needed) return 'Needs an update';
  if (row.state === 'offline') return 'Offline';
  return row.on ? undefined : 'Off';
}

/** On the row of the Mac that keeps the data, for whoever has a shared device they may move it to. */
export function MoveMenu({ chats }: { chats: Copy[] }) {
  const { rows } = useDevices();
  const targets = sharedOf(rows).filter((r) => r.may.includes('make_main'));
  if (!targets.length) return null;
  return (
    <Menu
      align="end"
      trigger={
        <Button size="sm" icon={<ArrowLeftRight />}>
          Move…
        </Button>
      }
    >
      {targets.map((r) => {
        const why = whyNot(r, chats);
        return (
          <MenuItem key={r.id} disabled={why !== undefined} end={why} onClick={() => void askMove(r.id)}>
            {r.name}
          </MenuItem>
        );
      })}
    </Menu>
  );
}

/** A lent Mac of the presser's own: not the one that keeps the data. */
const isOwnMac = (r: DeviceRow) => !r.master && r.mine && r.kind === 'mac' && !!r.node;

/** While no other device is shared: the presser's own Macs that could keep a copy. Nothing when they have none. */
export function ShareToCopy() {
  const { rows } = useDevices();
  const devices = useRead('devices.list', {}).data?.devices ?? [];
  const waiting = (id: string) => devices.find((d) => d.id === id)?.share_approval?.state === 'waiting';
  const own = rows.filter((r) => isOwnMac(r) && !waiting(r.id));
  if (sharedOf(rows).length || !own.length) return null;
  return (
    <div className="flex min-h-10 items-center border-t border-border pl-18 text-sm">
      <Menu
        trigger={
          <button
            type="button"
            className="flex items-center gap-2 text-muted outline-none hover:text-fg focus-visible:ring-2 focus-visible:ring-accent"
          >
            <Plus size={14} />
            Share a device to keep a copy…
          </button>
        }
      >
        {own.map((r) => (
          <MenuItem key={r.id} onClick={() => void askShare(r.id, { on: true })}>
            {r.name}
            {r.here && <span className="text-muted"> this Mac</span>}
          </MenuItem>
        ))}
      </Menu>
    </div>
  );
}
