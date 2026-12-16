// The accounts' pace in words, read the same by the Usage head and the status bar.
import { weekBudgets } from '@handline/app-core/usage';
import { paceWords } from '#src/usage/pace.ts';
import { useAccounts, useOutlook } from '@handline/app-data';
import { useNow } from '@handline/app-react';

export function usePace(): string | null {
  const accounts = useAccounts().data?.accounts;
  const budget = useOutlook('7d').data?.budget;
  const now = useNow();
  return accounts ? paceWords(accounts, weekBudgets(budget), now) : null;
}
