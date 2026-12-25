// action.cancel as the daemon answers it: one method that cancels a running, cancellable long action of any kind by its id. Each kind
// (a move, a login, a GitHub connection) says which of its rows an id names and how its own cancel runs; this finds it, refuses what
// cannot be cancelled and answers an ended one settled.
import type { LastAction, Role } from '@handline/contract';
import { Failure, invalidParams, refused, settled } from '#src/errors.ts';

/** Who is cancelling: the connection's role and caller key, and `ok` for the answer of a write that is done. */
export type Canceller = { role: Role; caller: string; ok: (said: string, extra?: object) => object };

/** What a kind knows of an id that is its own: the row, and its own cancel run as the caller. */
export type FoundAction = { action: LastAction; cancel: () => unknown };

/** A kind of long action the fake keeps. */
export type ActionSource = { findAction(id: number, by: Canceller): FoundAction | undefined };

/** One counter of ids for every kind, so an id names one action: the daemon's ids are its table's rows. */
let lastActionId = 0;
export const nextActionId = (): number => ++lastActionId;

export function cancelAction(sources: ActionSource[], p: Record<string, unknown>, by: Canceller): unknown {
  const id = p.id;
  if (typeof id !== 'number' || !Number.isInteger(id)) throw invalidParams("id is an action's id, as LastAction gives it", 'id');
  const found = sources.map((s) => s.findAction(id, by)).find((f) => f !== undefined);
  if (!found) throw new Failure('not_found', `no such action: ${id}`, { what: 'action', name: String(id) });
  const { action } = found;
  if (action.state !== 'running') throw settled({ outcome: action.state, same: action.state === 'cancelled', at: action.ended_at });
  if (!action.cancellable) throw refused({ gate: 'state', reason: 'This cannot be cancelled now.' });
  return found.cancel();
}
