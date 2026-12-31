// The status bar's way to Usage. While agents wait for an account it says so, and a click lists them with what gets each one going.
import { limitLine, shownLeft } from '@handline/app-core/usage';
import { useAgents } from '@handline/app-data';
import type { AgentView } from '@handline/client';
import { Gauge, KeyRound, TriangleAlert } from 'lucide-react';
import { useState, type RefObject } from 'react';
import { useLimitContext, useSetGoing } from '#src/chat/agent/SetGoing.tsx';
import { SwitchPick } from '#src/chat/agent/SwitchPick.tsx';
import { chatOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { openSettings } from '#src/settings/open.ts';
import type { useStatusRow } from '#src/sidebar/status.ts';
import { Button } from '#src/ui/Button.tsx';
import { Popover } from '#src/ui/Popover.tsx';
import { lookOf } from '#src/usage/tools.ts';
import { usePace } from '#src/usage/usePace.ts';

type Weeks = ReturnType<typeof useStatusRow>['weeks'];

const NOTICE = 'flex max-w-full min-w-0 items-center gap-1 pr-px tabular-nums hover:text-fg';

/** Why it waits, by its status reason: a usage limit, or no room to start (a slot or a paused account). */
const WAITS: Record<string, string> = { wall: 'usage limit', full: 'no room to start' };

export function UsageNotice({ bar, weeks }: { bar: RefObject<HTMLDivElement | null>; weeks: Weeks }) {
  const agents = useAgents().data?.agents ?? [];
  const waiting = agents.filter((a) => (a.status?.reason ?? '') in WAITS).sort((a, b) => a.name.localeCompare(b.name));
  const usage = useOpenable('usage');
  const pace = usePace();
  if (waiting.length) return <Waiting bar={bar} agents={waiting} />;
  return (
    <button
      type="button"
      {...usage}
      title={weekTitle(weeks)}
      className={`${NOTICE} hover:underline ${pace?.ahead ? 'text-warning-text' : ''}`}
    >
      <Gauge size={14} className="shrink-0" />
      <span className="truncate">{pace === null ? 'Usage' : `Usage · ${pace.text}`}</span>
    </button>
  );
}

function Waiting({ bar, agents }: { bar: RefObject<HTMLDivElement | null>; agents: AgentView[] }) {
  const [open, setOpen] = useState(false);
  const close = () => setOpen(false);
  const usage = useOpenable('usage', { onOpen: close });
  const context = useLimitContext();
  const count = agents.length === 1 ? '1 agent waits' : `${agents.length} agents wait`;
  const notice = `${count} · ${WAITS[agents[0].status!.reason]}`;
  const openAccounts = () => {
    close();
    openSettings({ section: 'accounts' });
  };
  const nothingHasRoom = agents.some((a) => a.limit_wait && limitLine(a.limit_wait, context).action === 'accounts');
  return (
    <Popover
      side="top"
      align="start"
      corner={bar}
      open={open}
      onOpenChange={setOpen}
      trigger={
        <button type="button" title={notice} className="flex max-w-full items-center gap-1 tabular-nums text-warning-text hover:text-fg">
          <TriangleAlert size={14} className="shrink-0" />
          <span className="truncate">{notice}</span>
        </button>
      }
    >
      <div className="flex w-118 max-w-full flex-col gap-1 whitespace-normal">
        <p className="px-2 pb-1 text-xs font-medium text-muted">Waiting for an account</p>
        {agents.map((a) => (
          <WaitingRow key={a.key} agent={a} close={close} />
        ))}
        <div className="mt-1 flex items-center gap-1 border-t border-border pt-2">
          <Button variant="ghost" size="sm" icon={<Gauge />} {...usage}>
            Open usage
          </Button>
          {nothingHasRoom && (
            <Button variant="ghost" size="sm" icon={<KeyRound />} onClick={openAccounts}>
              Accounts
            </Button>
          )}
        </div>
      </div>
    </Popover>
  );
}

function WaitingRow({ agent, close }: { agent: AgentView; close: () => void }) {
  const chat = useOpenable(chatOf(agent.key), { onOpen: close });
  const context = useLimitContext();
  const going = useSetGoing(agent.key);
  const line = agent.limit_wait && limitLine(agent.limit_wait, context);
  const words = line ? [line.subject, line.reason].filter(Boolean).join(' · ') : agent.status?.text;
  return (
    <div className="flex items-center gap-2 rounded-md hover:bg-hover/30">
      <button type="button" {...chat} className="flex min-w-0 flex-1 flex-col px-2 py-1.5 text-left">
        <span className="truncate text-sm text-fg">{agent.name}</span>
        <span className="text-xs break-words text-muted">{words}</span>
      </button>
      {(going?.go === 'switch' || going?.go === 'switch_tool') && (
        <span className="mr-1 shrink-0">
          <SwitchPick agent={agent.key} onMoveWindow={close} />
        </span>
      )}
    </div>
  );
}

/** The hover: a tool that runs short, else how much of its week each has left. */
function weekTitle(weeks: Weeks): string | undefined {
  const several = weeks.length > 1;
  const short = weeks.filter((w) => w.short).map((w) => lookOf(w.vendor).name);
  if (short.length) return `At this rate the ${several ? `${short.join(' and ')} ` : ''}week runs out before it resets`; // copy-ok: the hover says what "Runs short" means
  const left = weeks.flatMap((w) =>
    w.left_pct === null ? [] : [`${several ? `${lookOf(w.vendor).name} · ` : ''}Week ${shownLeft(w.left_pct)}% left`],
  );
  return left.join('\n') || undefined;
}
