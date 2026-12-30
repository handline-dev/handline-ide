// The split button that gets an agent off a usage limit, the same in the chat's bar and the status bar's panel: the best account of its
// own tool (else another tool's Switch window), and in its menu every account with room, under its tool.
import { shownLeftOfUsed, switchRows } from '@handline/app-core/usage';
import { toolName, useAccounts, useAgents, usePending, useWrite } from '@handline/app-data';
import { ArrowLeftRight, ArrowRight, Check, ChevronDown } from 'lucide-react';
import { useNow } from '@handline/app-react';
import { useRef } from 'react';
import { useLimitContext } from '#src/chat/agent/SetGoing.tsx';
import { openMoveSwitch } from '#src/chat/agent/MoveSwitch.tsx';
import { useLost } from '#src/connection/lost.ts';
import { Button } from '#src/ui/Button.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { ToolLogo } from '#src/ui/ToolLogo.tsx';
import { uuid } from '#src/ui/uuid.ts';

/** `primary`: the chat's filled button. `onMoveWindow`: told when a choice opens the Switch window, so a panel can close. */
export function SwitchPick({ agent, primary = false, onMoveWindow }: { agent: string; primary?: boolean; onMoveWindow?: () => void }) {
  const split = useRef<HTMLSpanElement>(null);
  const wait = useAgents().data?.agents.find((a) => a.key === agent)?.limit_wait;
  const accounts = useAccounts().data?.accounts ?? [];
  const { account: label, clock } = useLimitContext();
  const now = useNow();
  const lost = useLost();
  const switchNow = useWrite('agent.switch_now', agent);
  const pending = usePending('agent.switch_now').some((w) => w.agent === agent);
  if (!wait) return null;
  const rows = switchRows(accounts, wait, now);
  const vendorIn = (name: string) => accounts.find((a) => a.name === name)?.vendor;
  const spare = wait.accounts.length ? rows.find((r) => !r.current) : undefined;
  const best = spare?.name ?? wait.other_tools[0];
  const otherVendor = vendorIn(best ?? '');
  if (!best || !otherVendor) return null;
  const go = (name: string) => {
    const other = wait.other_tools.includes(name) ? accounts.find((a) => a.name === name) : undefined;
    if (!other) {
      switchNow.mutate({ agent, account: name, request_id: uuid() });
      return;
    }
    onMoveWindow?.();
    openMoveSwitch(agent, other, other.weekly ? shownLeftOfUsed(other.weekly.used_pct) : undefined);
  };
  const tools = [...new Set([wait.account, ...wait.accounts, ...wait.other_tools].map(vendorIn))];
  const meta = (r: (typeof rows)[number]) => {
    if (r.current) return wait.until ? `resets ${clock(wait.until)}` : null;
    return r.room === null ? null : [`${r.room}% left`, r.resets].filter(Boolean).join(' · ');
  };
  const look = primary ? ({ variant: 'primary' } as const) : {};
  const seam = primary ? 'border-l border-accent-fg/30 disabled:bg-accent! disabled:text-accent-fg!' : '-ml-px';
  return (
    <span ref={split} className="inline-flex">
      <Button
        {...look}
        size="sm"
        icon={<ArrowLeftRight />}
        className="rounded-r-none"
        busy={pending}
        disabled={lost}
        onClick={() => go(best)}
      >
        {spare
          ? `Use account ${label(spare.name)}${spare.room === null ? '' : ` · ${spare.room}% left`}`
          : `Switch to ${toolName(otherVendor)}…`}
      </Button>
      <Menu
        side="top"
        align="end"
        anchor={split}
        trigger={
          <Button
            {...look}
            size="sm"
            icon={<ChevronDown />}
            // One control with the busy button beside it, so it keeps its colour too.
            className={`rounded-l-none px-1.5 ${seam}`}
            disabled={pending || lost}
            aria-label="Other accounts"
          />
        }
      >
        {tools.map(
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
        )}
      </Menu>
    </span>
  );
}
