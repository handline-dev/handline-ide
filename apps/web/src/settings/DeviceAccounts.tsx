// A device's AI logins: the accounts logged in on it, each opening its account, and one Log in for the others. Over them, the logins agents
// wait for there.
import type { Account } from '@handline/client';
import {
  agentsWait,
  loggedInOn,
  loggingInOn,
  toolName,
  useAccounts,
  useAgents,
  useLoginNeed,
  useMyAccounts,
  useRead,
  useRequests,
  type LoginNeed,
} from '@handline/app-data';
import { ChevronRight, KeyRound, Plus } from 'lucide-react';
import { useLost } from '#src/connection/lost.ts';
import { useLitLoginNeeds } from '#src/settings/data/litDevice.ts';
import { Block } from '#src/settings/Meter.tsx';
import { openSettings } from '#src/settings/open.ts';
import { isSpare, type DeviceRow } from '#src/settings/data/devices.ts';
import { Button } from '#src/ui/Button.tsx';
import { Appearing, GrowList } from '#src/ui/Grow.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { ToolLogo } from '#src/ui/ToolLogo.tsx';
import { CancelLogin, LoginActions } from '#src/usage/LoginNeed.tsx';
import { useLoginWindow } from '#src/usage/LoginSteps.tsx';

/** This device's rows of Requests: a login its waiting agents need. */
export function LoginNeeds({ row }: { row: DeviceRow }) {
  const rows = useRequests().turn.flatMap((p) =>
    p.login_need && p.login_need.machine === row.node?.id ? [{ ...p, need: p.login_need }] : [],
  );
  const lit = useLitLoginNeeds(row.id);
  return (
    <Appearing gap={6}>
      {rows.length > 0 && (
        <div
          data-login-needs
          className={`flex flex-col divide-y divide-border rounded-xl border border-border px-4 transition-colors duration-700 ${lit ? 'bg-warning/15' : ''}`}
        >
          <GrowList>
            {rows.map((p) => (
              <NeedLine key={p.id} need={p.need} agents={p.agents?.length ?? 0} />
            ))}
          </GrowList>
        </div>
      )}
    </Appearing>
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
  const here = useAgentsHere(row.node);
  const node = row.node;
  // Their own Mac, or one whose Share is in force: a login there is what lets their tasks start on it.
  const mayLogIn = row.mine || !!node?.shared;
  if (!node || (isSpare(row) && !mayLogIn) || !accounts) return null;
  const running = (a: Account) => loggingInOn(a, node);
  const shown = accounts.filter((a) => loggedInOn(a, node) || running(a));
  return (
    <Block
      title="Logged in here"
      icon={<KeyRound size={16} />}
      action={
        mayLogIn && (
          <span className="ml-auto">
            <LogInHere
              accounts={mine.filter((a) => !shown.includes(a))}
              machine={node.id}
              offline={node.online ? undefined : `${node.name} is offline`}
            />
          </span>
        )
      }
    >
      {shown.length === 0 && <p className="px-4 py-2.5 text-sm text-muted">None</p>}
      {shown.map((a) => (
        <AccountLine
          key={a.name}
          account={a}
          agents={a.agents.filter((k) => here.has(k)).length}
          own={mine.includes(a)}
          running={running(a)}
        />
      ))}
    </Block>
  );
}

/** The agents whose workspace is on the device: an account's agents are cluster-wide, so a count for one device is narrowed to these. */
function useAgentsHere(node: DeviceRow['node']): Set<string> {
  const agents = useAgents().data?.agents;
  const workspaces = useRead('workspaces.list', {}).data?.workspaces;
  if (!node || !agents || !workspaces) return new Set();
  const onHere = new Set(workspaces.filter((w) => (w.machine ? w.machine === node.id : node.self)).map((w) => w.key));
  return new Set(agents.filter((a) => onHere.has(a.workspace)).map((a) => a.key));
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

function AccountLine({ account: a, agents, own, running }: { account: Account; agents: number; own: boolean; running: boolean }) {
  const line = (
    <>
      <ToolLogo tool={a.vendor} size={14} brand />
      <span className="min-w-0 flex-1 truncate text-sm text-fg">
        {toolName(a.vendor)} · <span className="text-muted">{a.label}</span>
      </span>
      <span className="shrink-0 text-xs text-muted tabular-nums">
        {agents === 0 ? 'No agents' : `${agents} ${agents === 1 ? 'agent' : 'agents'}`}
      </span>
    </>
  );
  // A login under way has its own button, so its row is not one.
  if (running)
    return (
      <div className="flex h-11 items-center gap-2.5 px-4">
        {line}
        <span className="flex items-center gap-2 text-sm text-muted">
          <Spinner />
          Logging in
          {own && <CancelLogin account={a} />}
        </span>
      </div>
    );
  return (
    <button
      type="button"
      onClick={() => openSettings({ section: 'accounts', account: a.name })}
      className="flex h-11 w-full items-center gap-2.5 px-4 text-left outline-none hover:bg-hover/30 focus-visible:bg-hover/30"
    >
      {line}
      <ChevronRight size={16} className="shrink-0 text-muted" aria-hidden />
    </button>
  );
}
