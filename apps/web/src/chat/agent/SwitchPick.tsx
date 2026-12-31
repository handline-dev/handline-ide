// What gets an agent off a usage limit, with a menu of every account with room, under its tool: the status bar's panel's split button (the
// best account of its own tool, else another tool's Switch window), and a bar's Change account.
import { switchRows } from '@handline/app-core/usage';
import { toolName, useAccounts, useAgentDetail, useMoveAccounts, usePending, useRead, useWrite } from '@handline/app-data';
import { ArrowLeftRight, ArrowRight, Check, ChevronDown, KeyRound } from 'lucide-react';
import { useNow } from '@handline/app-react';
import { useRef } from 'react';
import { useLimitContext } from '#src/chat/agent/SetGoing.tsx';
import { openMoveSwitch } from '#src/chat/agent/MoveSwitch.tsx';
import { openSettings } from '#src/settings/open.ts';
import { useLost } from '#src/connection/lost.ts';
import { Button } from '#src/ui/Button.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { ToolLogo } from '#src/ui/ToolLogo.tsx';
import { uuid } from '#src/ui/uuid.ts';

/** `onMoveWindow`: told when a choice opens the Switch window, so a panel can close. */
export function SwitchPick({ agent, onMoveWindow }: { agent: string; onMoveWindow?: () => void }) {
  const split = useRef<HTMLSpanElement>(null);
  const pick = useSwitchPick(agent, onMoveWindow);
  if (!pick) return null;
  const { best, spare, label, go, pending, lost, menu } = pick;
  return (
    <span ref={split} className="inline-flex">
      <Button size="sm" icon={<ArrowLeftRight />} className="rounded-r-none" busy={pending} disabled={lost} onClick={() => go(best)}>
        {spare
          ? `Use account ${label(spare.name)}${spare.room === null ? '' : ` · ${spare.room}% left`}`
          : `Switch to ${toolName(pick.vendor)}…`}
      </Button>
      <Menu
        side="top"
        align="end"
        anchor={split}
        trigger={
          <Button
            size="sm"
            icon={<ChevronDown />}
            // One control with the busy button beside it, so it keeps its colour too.
            className="-ml-px rounded-l-none px-1.5"
            disabled={pending || lost}
            aria-label="Other accounts"
          />
        }
      >
        {menu}
      </Menu>
    </span>
  );
}

/** The one button of a bar held at a limit: it opens the accounts. A task may wait on one before its agent stopped there. */
export function ChangeAccount({ agent, side }: { agent: string; side?: 'top' }) {
  const pick = useSwitchPick(agent);
  // Nothing to change to: the accounts are where one is added or looked at.
  if (!pick)
    return (
      <Button variant="primary" size="sm" icon={<KeyRound />} onClick={() => openSettings({ section: 'accounts' })}>
        Accounts
      </Button>
    );
  return (
    <Menu
      side={side}
      align="end"
      trigger={
        <Button variant="primary" size="sm" icon={<ArrowLeftRight />} busy={pick.pending} disabled={pick.lost}>
          Change account
        </Button>
      }
    >
      {pick.menu}
    </Menu>
  );
}

/** The accounts `agent` can switch to, what a choice does, and the menu of them; null when there is none to switch to. */
function useSwitchPick(agent: string, onMoveWindow?: () => void) {
  // Helpers too, which useAgents leaves out.
  const a = useRead('agents.list', {}).data?.agents.find((x) => x.key === agent);
  const stopped = a?.limit_wait;
  const { others, missing, vendor } = useMoveAccounts(agent, a?.account ?? '');
  const accounts = useAccounts().data?.accounts ?? [];
  const { account: label, clock } = useLimitContext();
  const now = useNow();
  const lost = useLost();
  const switchNow = useWrite('agent.switch_now', agent);
  const switching = usePending('agent.switch_now').some((w) => w.agent === agent);
  const move = useWrite('agent.move', agent);
  const moving = usePending('agent.move').some((w) => w.agent === agent);
  // An agent not stopped at the limit yet moves as from its settings, to any account logged in on its device.
  const refused = useAgentDetail(agent).data?.model_refused_on ?? [];
  // Those the move would refuse are left out.
  const ready = others.filter((x) => !missing(x) && !refused.some((r) => r.account === x.name));
  const wait = stopped ?? {
    account: a?.account ?? '',
    accounts: ready.filter((x) => x.vendor === vendor).map((x) => x.name),
    other_tools: ready.filter((x) => x.vendor !== vendor).map((x) => x.name),
    until: null,
    since: '',
    first_reset: null,
  };
  if (!stopped && !a?.account) return null;
  const rows = switchRows(accounts, wait, now).filter((r) => stopped || r.current || r.room !== 0);
  const vendorIn = (name: string) => accounts.find((a) => a.name === name)?.vendor;
  const spare = wait.accounts.length ? rows.find((r) => !r.current) : undefined;
  const best = spare?.name ?? wait.other_tools.find((name) => rows.some((r) => r.name === name));
  const otherVendor = vendorIn(best ?? '');
  if (!best || !otherVendor) return null;
  const go = (name: string) => {
    const other = wait.other_tools.includes(name) ? accounts.find((a) => a.name === name) : undefined;
    if (!other) {
      if (stopped) switchNow.mutate({ agent, account: name, request_id: uuid() });
      else move.mutate({ agent, account: name });
      return;
    }
    onMoveWindow?.();
    openMoveSwitch(agent, other);
  };
  const tools = [...new Set([wait.account, ...wait.accounts, ...wait.other_tools].map(vendorIn))];
  const meta = (r: (typeof rows)[number]) => {
    if (r.current) return wait.until ? `resets ${clock(wait.until)}` : null;
    return r.room === null ? null : [`${r.room}% left`, r.resets].filter(Boolean).join(' · ');
  };
  const menu = tools.map(
    (tool) =>
      tool && (
        <div key={tool}>
          <div className="flex items-center gap-1.5 px-2 pt-1.5 pb-0.5 text-xs text-muted">
            <ToolLogo tool={tool} size={12} />
            {toolName(tool)}
          </div>
          {rows
            .filter((r) => vendorIn(r.name) === tool)
            .map((r) => (
              <MenuItem
                key={r.name}
                disabled={r.current}
                icon={r.current ? <Check size={14} /> : <ArrowRight size={14} />}
                onClick={() => go(r.name)}
              >
                <span className="flex items-center gap-3">
                  <span className={`w-24 truncate ${r.name === best ? 'font-semibold' : ''}`}>
                    {label(r.name)}
                    {r.current && ' · now'}
                  </span>
                  <span className="text-xs whitespace-nowrap text-muted">{meta(r)}</span>
                </span>
              </MenuItem>
            ))}
        </div>
      ),
  );
  return { best, spare, vendor: otherVendor, label, go, pending: switching || moving, lost, menu };
}
