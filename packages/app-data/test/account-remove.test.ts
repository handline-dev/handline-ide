import { QueryClient } from '@tanstack/react-query';
import { describe, expect, it } from 'vitest';
import { accountLoginCancel, accountRemove } from '#src/account-remove.ts';
import { qk } from '#src/reads.ts';

const D = 'd1';
const run = (payload: object, patch = accountRemove, result?: object) => {
  const qc = new QueryClient();
  qc.setQueryData(qk.accounts(D), { accounts: [{ name: 'a' }, { name: 'b' }] });
  patch.reconcile?.({ qc, d: D, me: 'me', author: 'me', now: '', row: -1 }, payload as never, result as never);
  return (qc.getQueryData(qk.accounts(D)) as { accounts: { name: string }[] }).accounts.map((a) => a.name);
};

describe('removing an account', () => {
  it('a confirmed removal takes the row out of the list', () => {
    expect(run({ account: 'a' })).toEqual(['b']);
  });
  it('a dry run changes nothing', () => {
    expect(run({ account: 'a', dry_run: true })).toEqual(['a', 'b']);
  });
});

describe('cancelling a first login', () => {
  it('takes out the account the reply says was removed with it', () => {
    expect(run({ login_id: 'l1' }, accountLoginCancel, { accepted: true, account_removed: 'a' })).toEqual(['b']);
  });
  it('leaves the list alone when the account stays', () => {
    expect(run({ login_id: 'l1' }, accountLoginCancel, { accepted: true })).toEqual(['a', 'b']);
  });
});
