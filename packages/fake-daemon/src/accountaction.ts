// The login of an account as an action action.cancel names: found by the id of its last_action, cancelled by account.login_cancel as the
// caller calls it.
import type { ActionSource } from '#src/actioncancel.ts';
import type { FakeAccounts } from '#src/accounts.ts';

export const accountActions = (accounts: FakeAccounts): ActionSource => ({
  findAction(id, by) {
    const account = accounts.list().accounts.find((a) => a.last_action?.id === id);
    if (!account?.last_action) return undefined;
    const p = { login_id: account.login?.login_id };
    const cancel = () =>
      by.role === 'member'
        ? accounts.memberCall(by.caller, 'account.login_cancel', { p, accepted: by.ok })
        : accounts.call('account.login_cancel', p, by.ok);
    return { action: account.last_action, cancel };
  },
});
