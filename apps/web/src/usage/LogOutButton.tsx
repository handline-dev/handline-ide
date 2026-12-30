// An opened account's Log out: from one device, picked in a menu when several hold its login. Agents running on it there stop.
import type { Account, Node } from '@handline/client';
import { loggedInOn, useAgents, useRead, useWrite } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import { ChevronDown, Laptop, LogOut } from 'lucide-react';
import { useLost } from '#src/connection/lost.ts';
import { Button } from '#src/ui/Button.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { confirm } from '#src/ui/modal.tsx';

export function LogOutButton({ account: a }: { account: Account }) {
  const me = useMe();
  const lost = useLost();
  const nodes = (useRead('node.status', {}).data?.nodes ?? []).filter((n) => loggedInOn(a, n));
  const out = useLogOut(a);
  const [only] = nodes;
  if (!only || (a.person && a.person.key !== me)) return null;
  if (nodes.length === 1)
    return (
      <Button icon={<LogOut size={13} />} disabled={lost} onClick={() => out(only)}>
        Log out
      </Button>
    );
  return (
    <Menu
      trigger={
        <Button icon={<LogOut size={13} />} disabled={lost}>
          Log out
          <ChevronDown size={14} />
        </Button>
      }
    >
      {nodes.map((n) => (
        <MenuItem key={n.id} icon={<Laptop size={14} />} onClick={() => out(n)}>
          {n.name}
        </MenuItem>
      ))}
    </Menu>
  );
}

/** Asks, then logs the account out there, the daemon ending its agents' sessions on the device first; a refusal stays in the question. */
function useLogOut(a: Account) {
  const agents = useAgents().data?.agents ?? [];
  const logout = useWrite('account.logout', a.name, { inline: true });
  return (n: Node) => {
    const there = agents.filter((x) => a.agents.includes(x.key) && n.agents?.keys.includes(x.key));
    const k = there.length;
    void confirm({
      title: `Log ${a.label} out of ${n.name}?`,
      message: k ? `${k} ${k === 1 ? 'agent there stops' : 'agents there stop'}` : undefined,
      confirmText: k ? 'Stop and log out' : 'Log out',
      danger: k > 0,
      icon: <LogOut />,
      run: async () => {
        await logout.mutateAsync({ account: a.name, ...(n.self ? {} : { machine: n.id }), ...(k ? { stop_agents: true } : {}) });
      },
    });
  };
}
