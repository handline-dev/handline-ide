// The machine a workspace.create or folder.clone names: the daemon refuses one its runner does not answer on.
import type { Device } from '@handline/contract';
import { invalidParams, refused } from '#src/errors.ts';
import { SELF_NODE } from '#src/usage.ts';

/** The lent node machine names among rows (node.status's), null for none or the master's own; Off, offline or unknown is refused. */
export function reachIn(machine: unknown, rows: Record<string, unknown>[], devices: Device[]): string | null {
  if (machine === undefined || machine === null || machine === '' || machine === SELF_NODE) return null;
  if (typeof machine !== 'string') throw invalidParams('machine is a node id', 'machine');
  const row = rows.find((n) => n.id === machine);
  const up = row && row.on === true && row.online !== false && devices.find((d) => d.id === row.device)?.connected !== false;
  if (!up) throw refused({ gate: 'state', reason: `${String(row?.name ?? machine)} is offline` });
  return machine;
}
