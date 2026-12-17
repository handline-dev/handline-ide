// The week's word, read the same by the Usage head and the status bar: Runs short when the daemon says the week runs out before it
// resets (DaemonStatus.week_short), else the accounts' pace.
import { weekBudgets } from '@handline/app-core/usage';
import { paceWords } from '#src/usage/pace.ts';
import { useAccounts, useOutlook, useRead } from '@handline/app-data';
import { useNow } from '@handline/app-react';

export function usePace(): string | null {
  const accounts = useAccounts().data?.accounts;
  const budget = useOutlook('7d').data?.budget;
  const now = useNow();
  const short = useRead('daemon.status', {}).data?.week_short;
  if (short) return 'Runs short';
  return accounts ? paceWords(accounts, weekBudgets(budget), now) : null;
}
