// What turning a Mac's Share off does: nothing else to do, or for the Mac that keeps the data, where the data goes first.
import type { Copy } from '#src/settings/data/dataStatus.ts';
import type { DeviceRow } from '#src/settings/data/devices.ts';

export type Off =
  | { kind: 'plain' }
  /** The Mac that keeps the data, and no other is shared: it goes on keeping it. */
  | { kind: 'stays' }
  /** Others are shared, and the presser can move the data to none of them: it goes on keeping it. */
  | { kind: 'keeps' }
  | { kind: 'move'; to: DeviceRow }
  /** The presser could move the data, but no shared device of theirs can take it now. */
  | { kind: 'blocked'; on: DeviceRow; why: 'update' | 'stale' };

export function offOf(row: DeviceRow, rows: DeviceRow[], chats: Copy[]): Off {
  if (!row.master) return { kind: 'plain' };
  const shared = rows.filter((r) => !r.master && r.node?.shared);
  if (!shared.length) return { kind: 'stays' };
  const movable = shared.filter((r) => r.may.includes('make_main'));
  if (!movable.length) return { kind: 'keeps' };
  const copyOf = (r: DeviceRow) => chats.find((c) => c.node === r.node?.id && c.state !== 'stopped');
  const fresh = movable.filter((r) => copyOf(r));
  const able = fresh.filter((r) => !copyOf(r)?.update_needed);
  // One that is on and heard from goes first: a move to another is refused.
  const to = able.find((r) => r.on && r.state !== 'offline') ?? able[0];
  if (to) return { kind: 'move', to };
  if (fresh.length) return { kind: 'blocked', on: fresh[0], why: 'update' };
  return { kind: 'blocked', on: movable[0], why: 'stale' };
}
