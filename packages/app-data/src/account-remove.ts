import type { Account, Methods } from '@handline/client';
import type { QueryClient } from '@tanstack/react-query';
import { edit } from '#src/cache.ts';
import { qk } from '#src/reads.ts';
import type { Patch } from '#src/write-spec.ts';

const drop = (qc: QueryClient, d: string, account: string) =>
  edit<{ accounts: Account[] }>({
    qc,
    key: qk.accounts(d),
    fn: (l) => ({ ...l, accounts: l.accounts.filter((a) => a.name !== account) }),
  });

// The daemon sends no event for a removed account, so the confirmed removal takes the row out itself (a dry run changes nothing).
export const accountRemove: Patch = {
  reconcile: (c, p) => {
    const { account, dry_run } = p as { account: string; dry_run?: boolean };
    if (!dry_run) drop(c.qc, c.d, account);
  },
};

// Cancelling the first login of an account that was never logged in removes the account too, which the reply names.
export const accountLoginCancel: Patch = {
  reconcile: (c, _p, result) => {
    const removed = (result as Methods['account.login_cancel']['result'] | undefined)?.account_removed;
    if (removed) drop(c.qc, c.d, removed);
  },
};
