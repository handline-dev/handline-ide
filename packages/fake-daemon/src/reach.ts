// The machine a workspace.create or folder.clone names: the daemon refuses one its runner does not answer on.
import type { Device } from '@handline/contract';
import { invalidParams, refused } from '#src/errors.ts';
import { otherVersion } from '#src/lentnode.ts';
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

/** How long a lent machine is not heard from before it counts offline, and a move takes its workspace from its remote (nodes.OfflineAfter). */
const OFFLINE_AFTER_MS = 60_000;

/** A machine as workspace.move names it: its name, why it cannot take part now (set to Off, or offline; '' when it can), whether it is
 * offline, whether it has been for over OFFLINE_AFTER_MS (gone: a move off it clones from the remote), and the other Handline version
 * it runs (runs, as otherVersion says it: no workspace moves to it). Undefined for a node id no machine has. */
export function moveSideIn(
  node: string,
  {
    rows,
    devices,
    masterOn,
    buildAuto,
    now,
  }: { rows: Record<string, unknown>[]; devices: Device[]; masterOn: boolean; buildAuto: boolean; now: number },
): MoveSide | undefined {
  if (node === SELF_NODE) return { name: 'mac', down: masterOn ? '' : 'mac is set to Off', offline: false, gone: false, runs: '' };
  const row = rows.find((n) => n.id === node);
  if (!row) return undefined;
  const name = String(row.name ?? node);
  const offline = row.online === false || devices.find((d) => d.id === row.device)?.connected === false;
  const seen = typeof row.last_seen === 'string' ? Date.parse(row.last_seen) : NaN;
  const gone = offline && !(now - seen <= OFFLINE_AFTER_MS);
  const runs = otherVersion(String(row.version), { auto: buildAuto });
  if (row.on !== true) return { name, down: `${name} is set to Off`, offline, gone, runs };
  return { name, down: offline ? `${name} is offline` : '', offline, gone, runs };
}

export type MoveSide = { name: string; down: string; offline: boolean; gone: boolean; runs: string };
