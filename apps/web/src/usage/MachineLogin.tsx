// Log in on a device's row: the same login page and code as Settings > Accounts, run on that device.
import type { Account } from '@handline/client';
import { loginRunning } from '@handline/app-core/usage';
import { useAccounts, useWrite } from '@handline/app-data';
import { ChevronDown, LogIn } from 'lucide-react';
import { useEffect } from 'react';
import { Button } from '#src/ui/Button.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { openAccountSteps } from '#src/usage/LoginSteps.tsx';

/** `node` is the device's node id; `here` runs the login on this daemon's own machine; `vendor` is whose login is missing; `account`, when
 * given, is the one account it logs in. */
export function MachineLogin({
  node,
  here,
  vendor = 'claude',
  account,
}: {
  node: string | undefined;
  here: boolean;
  vendor?: string;
  account?: string;
}) {
  const machine = here ? undefined : node;
  const accounts = (useAccounts().data?.accounts ?? []).filter((a) => (account ? a.name === account : a.vendor === vendor));
  const login = useWrite('account.login');
  const started = login.data;
  const { account: name, machine: on } = login.variables ?? {};
  useEffect(() => {
    if (started?.url && name) openAccountSteps({ account: name, started, machine: on });
  }, [started, name, on]);
  if (!here && !node) return null;
  const running = accounts.find((a) => loginRunning(a) && a.login?.machine === machine);
  if (running) return <Running account={running} />;
  const start = (a: Account) => login.mutate({ account: a.name, ...(machine ? { machine } : {}) });
  const choices = accounts.filter((a) => !node || !a.machines.includes(node));
  if (choices.length === 0) return null;
  if (choices.length === 1)
    return (
      <Button icon={<LogIn />} busy={login.isPending} onClick={() => start(choices[0])}>
        Log in
      </Button>
    );
  return (
    <Menu
      align="end"
      trigger={
        <Button icon={<LogIn />} busy={login.isPending}>
          Log in
          <ChevronDown size={14} />
        </Button>
      }
    >
      {choices.map((a) => (
        <MenuItem key={a.name} onClick={() => start(a)}>
          {a.email ?? a.label}
        </MenuItem>
      ))}
    </Menu>
  );
}

function Running({ account: a }: { account: Account }) {
  const cancel = useWrite('account.login_cancel', a.name);
  return (
    <span className="flex items-center gap-2 text-sm text-muted">
      <Spinner />
      Logging in
      <Button variant="ghost" busy={cancel.isPending} onClick={() => cancel.mutate({ login_id: a.login?.login_id ?? '' })}>
        Cancel
      </Button>
    </span>
  );
}
