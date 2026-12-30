// The line under an account's 5-hour bar that says what happens when the window runs out, and where now stands in a window. Pure.
import type { Window } from '@handline/client';

type Usable = { name: string; vendor: string; not_picked?: { kind: string } | null };

/** The account a new start would pick instead of `account`: another of its tool that has room. With none, its agents wait for the reset. */
export function moveTarget(accounts: readonly Usable[] | undefined, account: { name: string; vendor: string }): string | undefined {
  return accounts?.find((u) => u.name !== account.name && u.vendor === account.vendor && (!u.not_picked || u.not_picked.kind === 'unfit'))
    ?.name;
}

/** "Moves to alpha at 14:05", or "Stops at 14:05" when no other account takes over. */
export const stopWords = ({ to, at }: { to?: string; at: string }): string => `${to ? `Moves to ${to}` : 'Stops'} at ${at}`;

/** How long until `iso`, short: 45m, 3h 10m, 2d 4h; null for none. */
export function untilShort(iso: string | null | undefined, now: number): string | null {
  if (!iso) return null;
  const m = Math.max(0, Math.round((Date.parse(iso) - now) / 60_000));
  if (m < 60) return `${m}m`;
  const h = Math.floor(m / 60);
  if (h < 24) return `${h}h ${m % 60}m`;
  return `${Math.floor(h / 24)}d ${h % 24}h`;
}

/** The share (0 to 1) of a window that has gone by at `now`; null when it has no reset time. It is `spanMs` long, or shorter when its vendor reset it
 * early and kept the reset time: then it began at `started_at`. */
export function windowElapsed(w: Pick<Window, 'resets_at' | 'started_at'> | null | undefined, spanMs: number, now: number): number | null {
  if (!w?.resets_at) return null;
  const resets = Date.parse(w.resets_at);
  const length = w.started_at ? resets - Date.parse(w.started_at) : spanMs;
  if (!(length > 0)) return null;
  return Math.min(1, Math.max(0, 1 - (resets - now) / length));
}
