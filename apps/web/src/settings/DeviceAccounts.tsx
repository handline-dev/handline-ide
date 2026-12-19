// A device's Accounts: each AI account the viewer may use, a check where it is logged in on this machine, else its Log in here.
import type { Account } from '@handline/client';
import { useAccounts, useAccountUsage, useWrite } from '@handline/app-data';
import { Check, Ellipsis, ExternalLink, LogOut } from 'lucide-react';
import { openSettings } from '#src/settings/open.ts';
import { isSpare, type DeviceRow } from '#src/settings/data/devices.ts';
import { IconButton } from '#src/ui/IconButton.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { ToolLogo } from '#src/ui/ToolLogo.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { MachineLogin } from '#src/usage/MachineLogin.tsx';

export function DeviceAccounts({ row }: { row: DeviceRow }) {
  const accounts = useAccounts().data?.accounts ?? [];
  const plans = new Map((useAccountUsage().data?.accounts ?? []).map((u) => [u.name, u.plan]));
  const node = row.node?.id;
  if (!node || isSpare(row) || accounts.length === 0) return null;
  return (
    <section className="flex flex-col">
      <h2 className="pb-2 text-base font-semibold text-fg">Accounts</h2>
      <div className="flex flex-col divide-y divide-border border-y border-border">
        {accounts.map((a) => (
          <AccountLine key={a.name} account={a} plan={plans.get(a.name)} row={row} node={node} />
        ))}
      </div>
    </section>
  );
}

function AccountLine({ account: a, plan, row, node }: { account: Account; plan?: string | null; row: DeviceRow; node: string }) {
  const on = a.machines.includes(node);
  const logout = useWrite('account.logout', a.name);
  const out = () =>
    logout.mutate({ account: a.name, ...(row.master ? {} : { machine: node }) }, { onError: (e) => toastFailed("Couldn't log out", e) });
  return (
    <div className="flex h-11 items-center gap-2.5">
      <ToolLogo tool={a.vendor} size={14} />
      <span className="truncate text-sm text-fg">{a.label}</span>
      {plan && <span className="shrink-0 text-xs text-muted capitalize">{plan}</span>}
      <span className="flex-1" />
      {on ? (
        <span title="Logged in" className="grid">
          <Check size={16} aria-label="Logged in" className="text-success" />
        </span>
      ) : (
        row.mine && <MachineLogin node={node} here={row.master} account={a.name} />
      )}
      <Menu
        side="bottom"
        align="end"
        trigger={
          <IconButton label={`More for ${a.label}`} className="size-7 rounded-md">
            <Ellipsis size={16} />
          </IconButton>
        }
      >
        {on && row.mine && (
          <MenuItem icon={<LogOut />} disabled={logout.isPending} onClick={out}>
            {`Log out of ${row.name}`}
          </MenuItem>
        )}
        <MenuItem icon={<ExternalLink />} onClick={() => openSettings({ section: 'accounts', account: a.name })}>
          Open in Accounts
        </MenuItem>
      </Menu>
    </div>
  );
}
