// A login a device misses, the same everywhere it is asked for: the account (a menu when several would do) and Log in, Add account when
// the person has none of that tool, and Cancel while one runs. Over the chat's message box it is a card.
import { useLoginNeed, useWrite, type LoginNeed } from '@handline/app-data';
import type { Account } from '@handline/client';
import { ChevronDown, KeyRound, Plus } from 'lucide-react';
import { useState } from 'react';
import { useLost } from '#src/connection/lost.ts';
import { Button } from '#src/ui/Button.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { ToolLogo } from '#src/ui/ToolLogo.tsx';
import { openConnectTool } from '#src/usage/ConnectTool.tsx';
import { useLoginWindow } from '#src/usage/LoginSteps.tsx';

export function AccountWord({ account: a, dim }: { account: Pick<Account, 'vendor' | 'label'>; dim?: boolean }) {
  return (
    <span className={`flex min-w-0 items-center gap-2 text-sm text-fg ${dim ? 'opacity-50' : ''}`}>
      <ToolLogo tool={a.vendor} size={14} brand />
      <span className="truncate">{a.label}</span>
    </span>
  );
}

/** The account a login is for: its name, or a menu when there are several. */
export function AccountPick({
  accounts,
  picked,
  onPick,
  disabled,
}: {
  accounts: Account[];
  picked: Account;
  onPick: (name: string) => void;
  disabled?: boolean;
}) {
  if (accounts.length < 2) return <AccountWord account={picked} />;
  return (
    <Menu
      trigger={
        <Button disabled={disabled} aria-label={`Account: ${picked.label}`}>
          <AccountWord account={picked} />
          <ChevronDown size={14} />
        </Button>
      }
    >
      {accounts.map((a) => (
        <MenuItem
          key={a.name}
          icon={<ToolLogo tool={a.vendor} size={14} brand />}
          checked={a.name === picked.name}
          onClick={() => onPick(a.name)}
        >
          {a.label}
        </MenuItem>
      ))}
    </Menu>
  );
}

export function CancelLogin({ account }: { account: Account }) {
  const cancel = useWrite('action.cancel', account.name);
  return (
    <Button busy={cancel.isPending} onClick={() => account.last_action && cancel.mutate({ id: account.last_action.id })}>
      Cancel
    </Button>
  );
}

/** `spread`: the button stands at the far end of the line; `connect`: it reads Connect and opens the window that picks the tool and logs in, `agent` the one waiting. */
export function LoginActions({
  need,
  spread,
  connect,
  agent,
  bare,
  size,
}: {
  need: LoginNeed;
  spread?: boolean;
  connect?: boolean;
  agent?: string;
  /** Only the button: the first account is logged in, no pick of another. */
  bare?: boolean;
  size?: 'sm' | 'md';
}) {
  const { accounts, running, offline } = useLoginNeed(need);
  const [chosen, setChosen] = useState<string>();
  const login = useLoginWindow();
  const lost = useLost();
  if (running) return <CancelLogin account={running} />;
  const picked = accounts.find((a) => a.name === chosen) ?? accounts[0];
  const { vendor, machine } = need;
  // Named by the daemon but not in the list read here yet: nothing to press until it is.
  const unread = need.accounts.length > 0 && !picked;
  const press = () => (connect ? void openConnectTool(need, agent) : void login.open({ account: picked?.name, vendor, machine }));
  return (
    <div className="flex min-w-0 items-center gap-2" title={offline}>
      {picked && !connect && !bare && <AccountPick accounts={accounts} picked={picked} onPick={setChosen} disabled={login.busy} />}
      <Button
        variant="primary"
        size={size}
        icon={connect || need.accounts.length ? <KeyRound /> : <Plus />}
        disabled={lost || unread || !!offline}
        busy={login.busy}
        className={spread ? 'ml-auto' : ''}
        onClick={press}
      >
        {connect ? 'Connect' : need.accounts.length ? 'Log in' : 'Add account'}
      </Button>
    </div>
  );
}
