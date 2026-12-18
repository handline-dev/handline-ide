// The week's word, read the same by the Usage head and the status bar, after the guess: Runs short when the daemon says the week runs
// out before it resets (DaemonStatus.week_short); behind pace only beside a loss the graph marks; else On pace.
import { unusedAtResets, weekBudgets } from '@handline/app-core/usage';
import { paceWords } from '#src/usage/pace.ts';
import { useAccounts, useOutlook, useRead } from '@handline/app-data';
import { useNow } from '@handline/app-react';

export function usePace(): string | null {
  const accounts = useAccounts().data?.accounts;
  const outlook = useOutlook('7d').data;
  const now = useNow();
  const short = useRead('daemon.status', {}).data?.week_short;
  if (short) return 'Runs short';
  if (!accounts) return null;
  const words = paceWords(accounts, weekBudgets(outlook?.budget), now);
  const lost = outlook ? unusedAtResets(outlook).sum : null;
  return words && !lost ? 'On pace' : words;
}
