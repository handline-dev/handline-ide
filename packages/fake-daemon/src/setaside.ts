// The fake daemon's set-aside boards: what a machine that was master kept aside when a newer master outranked it holds that this board
// lacks (device.set_aside), and the picks put back from it (device.put_back), as the Go daemon answers them.
import type { DevicesMethods } from '@handline/contract';
import { badRequest, refused } from '#src/errors.ts';

type Listing = DevicesMethods['device.set_aside']['result'];
type Item = Listing['items'][number];
type Result = DevicesMethods['device.put_back']['result']['put'][number];

export class FakeSetAside {
  private boards = new Map<string, Listing>();
  private next = 90_000;

  /** Keeps a set-aside board for a lent machine's device. */
  keep(device: string, board: Listing) {
    this.boards.set(device, board);
  }

  list(device: string): Listing {
    const b = this.boards.get(device);
    if (!b) throw refused({ gate: 'board', reason: 'this machine keeps no board set aside' });
    return b;
  }

  /** Tasks first, so a comment picked with its task goes under the task it became. */
  putBack(device: string, picks: unknown): DevicesMethods['device.put_back']['result'] {
    if (!Array.isArray(picks) || picks.length === 0) throw badRequest('items is a list of {kind, id}', 'items');
    const b = this.list(device);
    const ordered = [...(picks as { kind: string; id: number }[])].sort((x, y) => Number(y.kind === 'task') - Number(x.kind === 'task'));
    const became = new Map<number, number>();
    const put: Result[] = [];
    const refusedOnes: Result[] = [];
    for (const p of ordered) {
      const at = b.items.findIndex((it) => it.kind === p.kind && it.id === p.id);
      if (at < 0) {
        refusedOnes.push({ kind: p.kind, id: p.id, why: 'not on that board after the split, or put back already' });
        continue;
      }
      const it: Item = b.items[at];
      const task = it.task_here ?? (it.task === undefined ? undefined : became.get(it.task));
      if (it.kind !== 'task' && it.kind !== 'say' && task === undefined) {
        refusedOnes.push({ kind: p.kind, id: p.id, why: 'its task is not on this board: put the task back first' });
        continue;
      }
      b.items.splice(at, 1);
      const id = this.next++;
      if (it.kind === 'task') {
        became.set(it.id, id);
        for (const other of b.items) if (other.task === it.id) other.task_here = id;
      }
      put.push({ kind: p.kind, id: p.id, new_id: id });
    }
    return { put, refused: refusedOnes };
  }
}
