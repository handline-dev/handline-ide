// What workspace.move says, or why it refuses, as the daemon's wsmove does: a machine set to Off or offline, this side or that, or
// a target on another Handline version, is refused and the workspace stays where it was, except a lent machine offline for over a
// minute, which it leaves from its remote.
import type { Workspace } from '@handline/contract';
import { Failure, refused } from '#src/errors.ts';
import type { MoveSide } from '#src/reach.ts';

/** The two sides of moving ws off machine on to machine: an unknown target is not_found, and the machine it is on already refused. */
export function moveSides(moveSide: (node: string) => MoveSide | undefined, ws: Workspace, [on, machine]: [string, string]) {
  const to = moveSide(machine);
  if (!to) throw new Failure('not_found', `no machine ${machine}`, { what: 'machine', name: machine });
  if (machine === on) throw refused({ gate: 'state', reason: `${ws.name} is on ${to.name} already.` });
  const from = moveSide(on) ?? { name: on, down: `${on} is offline`, offline: false, gone: false, runs: '' };
  return { from, to };
}

/** The move's answer from machine from to machine to; remote is whether a folder has a remote to clone it from. */
export function movedSaid({ ws, from, to, remote }: { ws: Workspace; from: MoveSide; to: MoveSide; remote: (folder: string) => boolean }) {
  if (from.gone) return offlineSaid({ ws, from, to, remote });
  if (from.offline)
    throw refused({
      gate: 'state',
      reason: `${from.name} went offline under a minute ago: move ${ws.name} again in a minute, or when it is back.`,
    });
  if (from.down) throw refused({ gate: 'state', reason: `${from.down}: move ${ws.name} when it is back.` });
  cannotTake(to, ws);
  return `${ws.name} moved to ${to.name}: its agents' next sessions start there from their handoffs, and its folder on ${from.name} is removed once the first has started.`;
}

/** Refuses a target that is down, or on a Handline version the workspace's agents would wait for. */
function cannotTake(to: MoveSide, ws: Workspace) {
  if (to.down) throw refused({ gate: 'state', reason: `${to.down}: ${ws.name} can move there when it is back.` });
  if (to.runs) throw refused({ gate: 'state', reason: `${to.name} runs ${to.runs}.` });
}

/** A move off a machine offline for over a minute: each folder is cloned on the target from its remote (a seeded repo has one; a plain
 * or a made folder none, and stays behind, named), and a main folder with none is refused, as its only copy is on that machine. */
function offlineSaid({ ws, from, to, remote }: { ws: Workspace; from: MoveSide; to: MoveSide; remote: (folder: string) => boolean }) {
  cannotTake(to, ws);
  const folders = ws.folders.map((f) => f.path);
  if (!folders.length) throw refused({ gate: 'state', reason: `${ws.name} has no folder to move.` });
  if (!remote(folders[0])) throw refused({ gate: 'state', reason: `${ws.name} has no remote: its only copy is on ${from.name}.` });
  const left = folders.filter((f) => !remote(f));
  return (
    `${ws.name} moved to ${to.name} from its remote: its agents' next sessions start there from their handoffs and their branches' last ` +
    `pushed commits. Work not pushed from ${from.name} stays there.` +
    (left.length ? ` ${left.join(', ')} has no remote, so it stays on ${from.name}.` : '')
  );
}
