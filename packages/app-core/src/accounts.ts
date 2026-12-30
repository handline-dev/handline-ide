// What an account says about itself: whether a login runs, and what a usage window reads at a time. Pure: the page passes the time.
import type { Account, Window } from '@handline/client';
import { day, shortSpan } from '#src/time.ts';

/** A login the daemon has not ended: the URL (when this app started it) and the code box belong to it. */
export const loginRunning = (a: Account): boolean => a.login?.state === 'waiting' || a.login?.state === 'code_sent';

/** The whole percent shown as left of a left percent: every "% left" goes through it, so two places never round one value apart. */
export const shownLeft = (leftPct: number): number => Math.min(100, Math.max(0, Math.round(leftPct)));
/** shownLeft of a used percent. */
export const shownLeftOfUsed = (usedPct: number): number => shownLeft(100 - usedPct);

/** Past this age a reading is shown with how old it is. */
export const STALE_S = 5 * 60;

/** What one window's number may honestly say. `not-open`: read, but no such window is open. */
export type WindowRead = { kind: 'pct'; pct: number; ago: string | null } | { kind: 'ended' } | { kind: 'not-open' } | { kind: 'none' };

export function windowRead(w: Window | null, ageS: number | null | undefined, now: number): WindowRead {
  if (!w) return ageS == null ? { kind: 'none' } : { kind: 'not-open' };
  if (w.resets_at && Date.parse(w.resets_at) <= now) return { kind: 'ended' };
  const ago = ageS != null && ageS > STALE_S ? shortSpan(ageS) : null;
  return { kind: 'pct', pct: Math.round(w.used_pct), ago };
}

/** The percent used a window may show: none once it has ended or with no reading, 0 while no window is open. */
export function shownUsed(w: Window | null, ageS: number | null | undefined, now: number): number | null {
  const read = windowRead(w, ageS, now);
  return read.kind === 'pct' ? read.pct : read.kind === 'not-open' ? 0 : null;
}

/** The day a subscription ends, as "Nov 30"; null when it does not end. */
export function endsOn(a: Pick<Account, 'cycle'>): string | null {
  if (!a.cycle.on || !a.cycle.end) return null;
  const [y, m, d] = a.cycle.end.split('-').map(Number);
  return day(new Date(y ?? 0, (m ?? 1) - 1, d ?? 1).toISOString());
}

/** How a window is coloured: ok, warn (amber) or bad (red). */
export type WindowTone = 'ok' | 'warn' | 'bad';

/** A window's colour from the daemon's verdict at its pace (Window.outlook): red with nothing left, amber when it runs out before its reset. */
export const outlookTone = (w: Pick<Window, 'outlook'> | null | undefined): WindowTone =>
  w?.outlook === 'out' ? 'bad' : w?.outlook === 'short' ? 'warn' : 'ok';

/** An account's week: amber only when it runs out before its reset while its tool's accounts together run short too (`weekShort`), since the
 *  nearest reset is spent first on purpose and one account running out is no problem while the others have room. */
export const weekTone = (w: Pick<Window, 'outlook'> | null | undefined, weekShort: boolean): WindowTone => {
  const tone = outlookTone(w);
  return tone === 'warn' && !weekShort ? 'ok' : tone;
};
