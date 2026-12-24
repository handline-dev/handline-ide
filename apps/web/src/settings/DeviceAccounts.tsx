// A device's AI logins: the accounts logged in on it, each with its log out, and one Log in for the others. Over them, the logins agents
// wait for there.
import type { Account } from '@handline/client';
import {
  agentsWait,
  loggedInOn,
  loggingInOn,
  useAccounts,
  useAccountUsage,
  useLoginNeed,
  useMyAccounts,
  useRequests,
  useWrite,
  type LoginNeed,
} from '@handline/app-data';
import { Ellipsis, ExternalLink, KeyRound, LogOut, Plus } from 'lucide-react';
import { useLost } from '#src/connection/lost.ts';
import { useLitLoginNeeds } from '#src/settings/data/litDevice.ts';
import { openSettings } from '#src/settings/open.ts';
import { isSpare, type DeviceRow } from '#src/settings/data/devices.ts';
import { Button } from '#src/ui/Button.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { ToolLogo } from '#src/ui/ToolLogo.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { CancelLogin, LoginActions } from '#src/usage/LoginNeed.tsx';
import { useLoginWindow } from '#src/usage/LoginSteps.tsx';

/** This device's rows of Requests: a login its waiting agents need. */
export function LoginNeeds({ row }: { row: DeviceRow }) {
  const rows = useRequests().turn.flatMap((p) =>
    p.login_need && p.login_need.machine === row.node?.id ? [{ ...p, need: p.login_need }] : [],
  );
  const lit = useLitLoginNeeds(row.id);
  if (rows.length === 0) return null;
  return (
    <div
      data-login-needs
      className={`flex flex-col divide-y divide-border border-y border-border transition-colors duration-700 ${lit ? 'bg-warning/15' : ''}`}
    >
      {rows.map((p) => (
        <NeedLine key={p.id} need={p.need} agents={p.agents?.length ?? 0} />
      ))}
    </div>
  );
}

function NeedLine({ need, agents }: { need: LoginNeed; agents: number }) {
  const { needs, running, failed } = useLoginNeed(need);
  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-2 py-2 text-sm">
      <span className="grid w-4 shrink-0 place-items-center">{running ? <Spinner /> : <KeyRound size={14} />}</span>
      <span className="flex min-w-0 flex-1 flex-col">
        <span>{needs}</span>
        <span className="text-xs text-muted">{agentsWait(agents)}</span>
        {failed && <span className="break-words text-danger">{failed}</span>}
      </span>
      <LoginActions need={need} />
    </div>
  );
}

export function DeviceAccounts({ row }: { row: DeviceRow }) {
  const accounts = useAccounts().data?.accounts;
  const mine = useMyAccounts();
  const plans = new Map((useAccountUsage().data?.accounts ?? []).map((u) => [u.name, u.plan]));
  const node = row.node;
  if (!node || isSpare(row) || !accounts) return null;
  const running = (a: Account) => loggingInOn(a, node);
  const shown = accounts.filter((a) => loggedInOn(a, node) || running(a));
  return (
    <section className="flex flex-col">
      <div className="flex min-h-8 items-center justify-between pb-2">
        <h2 className="text-base font-semibold text-fg">AI logins</h2>
        {row.mine && (
          <LogInHere
            accounts={mine.filter((a) => !shown.includes(a))}
            machine={node.id}
            offline={node.online ? undefined : `${node.name} is offline`}
          />
        )}
      </div>
      {shown.length === 0 && <p className="px-4 py-2.5 text-sm text-muted">None</p>}
      {shown.length > 0 && (
        <div className="flex flex-col divide-y divide-border border-y border-border">
          {shown.map((a) => (
            <AccountLine key={a.name} account={a} plan={plans.get(a.name)} row={row} machine={node.id} running={running(a)} />
          ))}
        </div>
      )}
    </section>
  );
}

/** Logs in one of the accounts not logged in on the device: a menu when there are several, nothing when there is none. */
function LogInHere({ accounts, machine, offline }: { accounts: Account[]; machine: string; offline?: string }) {
  const login = useLoginWindow();
  const lost = useLost();
  const [only] = accounts;
  if (!only) return null;
  const start = (a: Account) => void login.open({ account: a.name, vendor: a.vendor, machine });
  const look = { icon: <Plus />, busy: login.busy, disabled: lost || !!offline };
  if (accounts.length === 1)
    return (
      <span title={offline}>
        <Button {...look} onClick={() => start(only)}>
          Log in
        </Button>
      </span>
    );
  return (
    <Menu
      align="end"
      trigger={
        <Button {...look} title={offline}>
          Log in
        </Button>
      }
    >
      {accounts.map((a) => (
        <MenuItem key={a.name} icon={<ToolLogo tool={a.vendor} size={14} brand />} onClick={() => start(a)}>
          {a.label}
        </MenuItem>
      ))}
    </Menu>
  );
}

function AccountLine({
  account: a,
  plan,
  row,
  machine,
  running,
}: {
  account: Account;
  plan?: string | null;
  row: DeviceRow;
  machine: string;
  running: boolean;
}) {
  const logout = useWrite('account.logout', a.name);
  const out = () =>
    logout.mutate({ account: a.name, ...(row.master ? {} : { machine }) }, { onError: (e) => toastFailed("Couldn't log out", e) });
  return (
    <div className="flex h-11 items-center gap-2.5">
      <ToolLogo tool={a.vendor} size={14} brand />
      <span className="truncate text-sm text-fg">{a.label}</span>
      {plan && <span className="shrink-0 text-xs text-muted capitalize">{plan}</span>}
      {running ? (
        <span className="flex items-center gap-2 text-sm text-muted">
          <Spinner />
          Logging in
          {row.mine && <CancelLogin account={a} />}
        </span>
      ) : (
        <Menu
          side="bottom"
          align="end"
          trigger={
            <IconButton label={`More for ${a.label}`} className="size-7 rounded-md">
              <Ellipsis size={16} />
            </IconButton>
          }
        >
          {row.mine && (
            <MenuItem icon={<LogOut />} disabled={logout.isPending} onClick={out}>
              {`Log out of ${row.name}`}
            </MenuItem>
          )}
          <MenuItem icon={<ExternalLink />} onClick={() => openSettings({ section: 'accounts', account: a.name })}>
            Open in Accounts
          </MenuItem>
        </Menu>
      )}
    </div>
  );
}
