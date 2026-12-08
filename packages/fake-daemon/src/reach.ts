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

/** A machine as workspace.move names it: its name and why it cannot take part now (set to Off, or offline; '' when it can).
 * Undefined for a node id no machine has. */
export function moveSideIn(
  node: string,
  { rows, devices, masterOn }: { rows: Record<string, unknown>[]; devices: Device[]; masterOn: boolean },
): { name: string; down: string } | undefined {
  if (node === SELF_NODE) return { name: 'mac', down: masterOn ? '' : 'mac is set to Off' };
  const row = rows.find((n) => n.id === node);
  if (!row) return undefined;
  const name = String(row.name ?? node);
  if (row.on !== true) return { name, down: `${name} is set to Off` };
  const up = row.online !== false && devices.find((d) => d.id === row.device)?.connected !== false;
  return { name, down: up ? '' : `${name} is offline` };
}
