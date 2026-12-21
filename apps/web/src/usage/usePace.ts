// Each tool's word for its week, read the same by the Usage head and the status bar, over that tool's accounts only.
import { byTool, toolOutlook } from '#src/usage/toolOutlook.ts';
import { unusedAtResets, weekBudgets } from '@handline/app-core/usage';
import { paceWords, toolPace, worstPace, type Pace } from '#src/usage/pace.ts';
import { isMetered, lookOf } from '#src/usage/tools.ts';
import { useAccounts, useOutlook, useRead } from '@handline/app-data';
import { useNow } from '@handline/app-react';

/** Whether a tool's accounts together run out within the week ahead (DaemonStatus.weeks). */
export const useRunsShort = (vendor: string): boolean =>
  useRead('daemon.status', {}).data?.weeks?.find((w) => w.vendor === vendor)?.short ?? false;

export function useToolPaces(): { vendor: string; name: string; pace: Pace | null }[] {
  const accounts = useAccounts().data?.accounts ?? [];
  const outlook = useOutlook('7d').data;
  const now = useNow();
  const weeks = useRead('daemon.status', {}).data?.weeks;
  return byTool(accounts)
    .filter((t) => isMetered(t.vendor))
    .map((t) => {
      const own = toolOutlook(outlook, t.vendor);
      const words = paceWords(t.accounts, weekBudgets(own?.budget), now);
      const short = weeks?.find((w) => w.vendor === t.vendor)?.short ?? false;
      const loses = own !== null && unusedAtResets(own).sum !== null;
      return { vendor: t.vendor, name: lookOf(t.vendor).name, pace: toolPace({ words, short, loses }) };
    });
}

export function usePace(): Pace | null {
  const paces = useToolPaces();
  return worstPace(paces);
}
