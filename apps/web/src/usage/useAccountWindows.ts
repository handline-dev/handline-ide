import { accountWindows } from '@handline/app-core/usage';
import { useAccountUsage } from '@handline/app-data';
import type { Account } from '@handline/client';

/** An account's short and long usage windows, as long as its vendor says. */
export function useAccountWindows(a: Pick<Account, 'name' | 'five_hour' | 'weekly'>) {
  const read = useAccountUsage().data?.accounts.find((u) => u.name === a.name);
  return accountWindows(a, read?.windows);
}
