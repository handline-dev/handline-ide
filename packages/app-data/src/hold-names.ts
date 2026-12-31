// The names a cause of a wait is said with.
import { accountLabel } from '@handline/app-core/usage';
import { useAccounts, useRead } from '#src/read.ts';

/** A device's and an account's name, as the line of a cause has them. */
export function useHoldNames() {
  const nodes = useRead('node.status', {}).data?.nodes;
  const accounts = useAccounts().data?.accounts;
  return {
    device: (node: string) => nodes?.find((n) => n.id === node)?.name ?? 'Device',
    account: (name: string) => accountLabel(accounts, name),
  };
}
