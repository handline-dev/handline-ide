import { ago, day, until } from '@handline/app-core/shared';
import { meteredAccounts } from '#src/usage/toolOutlook.ts';
import { creditsLine, unusedLine, weekTone } from '@handline/app-core/usage';
import { useAccountUsage, useOutlook } from '@handline/app-data';
import { useNow } from '@handline/app-react';
import { useSettingItem } from '#src/settings/data/settingItem.ts';
import type { Account } from '@handline/client';
import type { ReactNode, MouseEvent } from 'react';
import { Hand, Pencil } from 'lucide-react';
import { IconButton } from '#src/ui/IconButton.tsx';
import { AgentStack, useAccountAgents } from '#src/usage/AgentStack.tsx';
import { AccountEmail } from '#src/usage/AccountEmail.tsx';
import { MachineChips } from '#src/usage/MachineChips.tsx';
import { StopFoot } from '#src/usage/StopTime.tsx';
import { ToolMark } from '#src/usage/ToolMark.tsx';
import { lookOf } from '#src/usage/tools.ts';
import { useRunsShort } from '#src/usage/usePace.ts';
import { useAccountWindows } from '#src/usage/useAccountWindows.ts';
import { UsageBar } from '#src/usage/UsageBar.tsx';

const FIVE_HOURS = 5 * 3_600_000;
/** 5-hour and Week share the room; Agents keeps enough for its label and "64 working" on one line. Narrow, one under the other. */
const COLUMNS = 'usage-cols gap-y-1.5';

/** The day a subscription ends, as "Nov 30"; null when it does not end. */
function endsOn(a: Account): string | null {
  if (!a.cycle.on || !a.cycle.end) return null;
  return day(`${a.cycle.end} 12:00`);
}

/** The row both Usage and Settings draw for an account; `bars` off leaves its name alone, for a row whose Log in button names the email. */
export function AccountFacts({
  account: a,
  plan,
  bars = true,
  chips = true,
  note,
  grouped,
  onRename,
}: {
  account: Account;
  plan?: string | null;
  bars?: boolean;
  /** The devices it is logged in on; Usage shows them, Settings does not. */
  chips?: boolean;
  note?: ReactNode;
  /** Under its tool's heading, which has the mark. */
  grouped?: boolean;
  /** A pencil right after the name, shown on hover in a slot kept for it. */
  onRename?: () => void;
}) {
  const out = a.login_state === 'needs_login';
  const ends = endsOn(a);
  const outlook = useOutlook('24h').data;
  const mine = outlook?.by_account?.find((b) => b.account === a.name);
  const budget = meteredAccounts(outlook).find((b) => b.account === a.name);
  const credits = creditsLine(budget?.extra);
  const [short, long] = useAccountWindows(a);
  const noShort = short.none || (short.spanMs === FIVE_HOURS && mine?.five_hour === false);
  const unused = unusedLine(mine?.forecast, until(mine?.forecast?.at));
  const weekShort = useRunsShort(a.vendor);
  const look = lookOf(a.vendor);
  const unread = (a.age_s ?? null) === null && !a.five_hour && !a.weekly;
  const readFoot = useReadFoot({ readAt: budget?.read_at, resetsAt: long.w?.resets_at });
  const held = useHeld(a.name);
  const rename = (e: MouseEvent<HTMLButtonElement>) => {
    e.stopPropagation();
    onRename?.();
  };
  return (
    <div className={`group/account flex min-w-0 flex-1 flex-col gap-3 @md:flex-row @md:items-center @md:gap-6 `}>
      <div className="flex min-w-0 flex-col @md:w-40 @md:shrink-0 @4xl:w-48">
        <span className="flex items-start gap-1.5 text-sm font-medium text-fg">
          {!grouped && (
            <span title={look.name} className="mt-0.5 shrink-0">
              <ToolMark vendor={a.vendor} />
            </span>
          )}
          <span className="min-w-0 break-words">
            {a.label}
            {onRename && (
              <span className="ml-1 hidden align-middle group-hover/account:inline-flex focus-within:inline-flex">
                <IconButton label={`Rename ${a.label}`} size="sm" onClick={rename}>
                  <Pencil size={12} />
                </IconButton>
              </span>
            )}
          </span>
        </span>
        {bars && (
          <span className="flex min-w-0 gap-1 text-xs text-muted">
            <AccountEmail account={a} />
            {ends && <span className="shrink-0">{`${a.email ? '· ' : ''}ends ${ends}`}</span>}
          </span>
        )}
        {(plan || (bars && credits?.chip) || (bars && chips && (a.machines ?? []).length > 0)) && (
          <span className="mt-1 flex min-w-0 flex-wrap items-center gap-1">
            {plan && <span className="shrink-0 rounded border border-border px-1 text-xs font-normal text-muted capitalize">{plan}</span>}
            {bars && credits?.chip && (
              <span title={credits.text} className="shrink-0 rounded bg-warning/15 px-1 text-xs font-normal text-warning-text tabular-nums">
                {credits.chip}
              </span>
            )}
            {bars && chips && <MachineChips ids={a.machines ?? []} bare />}
          </span>
        )}
        {note}
      </div>
      {/* One grid for every row, whatever it holds, so the columns line up from row to row. */}
      {bars && !out && (
        <div className={`grid min-w-0 flex-1 gap-x-4 ${COLUMNS}`}>
          <div className="min-w-0">
            <UsageBar
              stacked
              name={short.name}
              span={short.spanMs}
              w={short.w}
              age={a.age_s}
              none={noShort || (unread && '–')}
              fill={look.fill}
              foot={<StopFoot account={a} />}
            />
          </div>
          <div className="min-w-0">
            <UsageBar
              stacked
              name={long.name}
              span={long.spanMs}
              w={long.w}
              // Its foot says how old the reading is, so it is not marked as an old one.
              age={look.atTurns && !unread ? 0 : a.age_s}
              none={long.none}
              fill={look.fill}
              foot={look.atTurns ? readFoot : unused}
              tone={weekTone(long.w, weekShort)}
            />
          </div>
          <div className={`min-w-0 ${a.agents.length ? '' : 'hidden @md:block'}`}>
            <AgentsBar account={a} held={held} />
          </div>
        </div>
      )}
    </div>
  );
}

/** The week's foot of a tool read only at its own turns: "read 2h ago · resets in 5d". */
function useReadFoot({ readAt, resetsAt }: { readAt: string | null | undefined; resetsAt: string | null | undefined }): string {
  const now = useNow();
  const reset = resetsAt ? Date.parse(resetsAt) : 0;
  const parts = [readAt && `read ${ago(readAt, now)} ago`, reset > now && `resets in ${until(resetsAt, now)}`];
  return parts.filter(Boolean).join(' · ');
}

/** Whether the pace policy keeps extra agents off this account: it is over its weekly pace line. */
function useHeld(name: string): boolean {
  const policy = useSettingItem('usage_policy').value;
  const pace = useAccountUsage().data?.accounts.find((u) => u.name === name)?.pace;
  return policy === 'pace' && pace?.state === 'over';
}

/** The agents on an account as Town faces and how many sessions work over them. */
function AgentsBar({ account: a, held }: { account: Account; held: boolean }) {
  const { ordered, working } = useAccountAgents(a);
  return (
    <div className="flex flex-col gap-2">
      <div className="flex justify-between gap-6 text-xs">
        <span className="flex shrink-0 items-center gap-1 text-muted">
          Agents
          {held && (
            <span role="img" aria-label="No extra agents" title="No extra agents" className="text-fg">
              <Hand size={12} aria-hidden />
            </span>
          )}
        </span>
        {a.agents.length > 0 && (
          <span className="truncate whitespace-nowrap text-fg tabular-nums">{a.paused ? <PausedMark /> : `${working} working`}</span>
        )}
      </div>
      {a.agents.length ? (
        <AgentStack ordered={ordered} />
      ) : a.paused ? (
        <span className="flex items-center gap-1.5 text-xs text-fg">
          <span aria-hidden className="size-1.5 rounded-full bg-muted" />
          Paused
        </span>
      ) : (
        <span className="text-xs text-muted">No agents</span>
      )}
    </div>
  );
}

function PausedMark() {
  return (
    <span className="inline-flex items-center gap-1.5 text-xs text-fg">
      <span aria-hidden className="size-1.5 rounded-full bg-muted" />
      Paused
    </span>
  );
}
