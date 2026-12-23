// Each tool's word for its week, read the same by the Usage head and the status bar, over that tool's accounts only.
import { byTool, toolOutlook } from '#src/usage/toolOutlook.ts';
import { poolRunsOut, resetAfter } from '@handline/app-core/usage';
import { dayClock } from '@handline/app-core/shared';
import { weekState, worstPace, type Pace } from '#src/usage/pace.ts';
import { isMetered, lookOf } from '#src/usage/tools.ts';
import { useAccounts, useOutlook, useRead } from '@handline/app-data';
import { useNow } from '@handline/app-react';

/** Whether a tool's accounts together run out within the week ahead (DaemonStatus.weeks). */
export const useRunsShort = (vendor: string): boolean =>
  useRead('daemon.status', {}).data?.weeks?.find((w) => w.vendor === vendor)?.short ?? false;

/** The share of a tool's week used: its pooled budget's, else the average of its accounts with a current reading; null with none. */
function usedOf(left: number | null | undefined, accounts: { login_state: string; weekly?: { used_pct: number } | null }[]): number | null {
  if (left !== null && left !== undefined) return Math.min(100, Math.max(0, 100 - left));
  const read = accounts.flatMap((a) => (a.login_state !== 'needs_login' && a.weekly ? [a.weekly.used_pct] : []));
  return read.length ? read.reduce((x, y) => x + y, 0) / read.length : null;
}

export function useToolPaces(): { vendor: string; name: string; pace: Pace | null }[] {
  const accounts = useAccounts().data?.accounts ?? [];
  const outlook = useOutlook('7d').data;
  const now = useNow();
  return byTool(accounts)
    .filter((t) => isMetered(t.vendor))
    .map((t) => {
      const own = toolOutlook(outlook, t.vendor);
      const out = own && own.budget.left_pct !== null ? poolRunsOut(own) : null;
      const resets = t.accounts.flatMap((a) => (a.weekly?.resets_at && Date.parse(a.weekly.resets_at) > now ? [a.weekly.resets_at] : []));
      const afterOut = out && own ? resetAfter(own, out) : null;
      const reset = afterOut ?? resets.sort().at(0) ?? null;
      const used = usedOf(own?.budget.left_pct, t.accounts);
      return { vendor: t.vendor, name: lookOf(t.vendor).name, pace: weekState({ used, out, reset, day: dayClock }) };
    });
}

export function usePace(): Pace | null {
  const paces = useToolPaces();
  return worstPace(paces);
}
