// The week's word, read the same by the Usage head and the status bar, after the guess: how far ahead past the on-pace band; else Runs
// short when the daemon says the week runs out before it resets (DaemonStatus.week_short); behind pace only beside a loss the graph
// marks; else On pace.
import { unusedAtResets, weekBudgets } from '@handline/app-core/usage';
import { paceWords, type Pace } from '#src/usage/pace.ts';
import { useAccounts, useOutlook, useRead } from '@handline/app-data';
import { useNow } from '@handline/app-react';

export function usePace(): Pace | null {
  const accounts = useAccounts().data?.accounts;
  const outlook = useOutlook('7d').data;
  const now = useNow();
  const short = useRead('daemon.status', {}).data?.week_short;
  const words = accounts ? paceWords(accounts, weekBudgets(outlook?.budget), now) : null;
  if (words?.ahead) return words;
  if (short) return { text: 'Runs short', ahead: true };
  if (!words) return null;
  const lost = outlook ? unusedAtResets(outlook).sum : null;
  return lost ? words : { text: 'On pace', ahead: false };
}
