// The marks on an agent's row, each explaining itself on click for this agent, from what the row already reads.
/* eslint-disable handline/copy -- the approved words of the marks' popovers, which design A writes as sentences */
/* eslint-disable no-restricted-syntax -- a button in a popover: its click opens the page it names, not a row */
import { ACTIVITY_WORD, queuedBehind, type Activity } from '@handline/app-core/shared';
import { useNameOf } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import type { AgentView } from '@handline/client';
import { Globe, ListChecks, MessageSquare, Monitor, Server } from 'lucide-react';
import type { ReactNode } from 'react';
import { holdLine, waitsOf } from '#src/layout/agentList.ts';
import { chatOf, withAgent } from '#src/layout/kinds.tsx';
import { useOpenTab } from '#src/layout/openTab.tsx';
import { pageServersOf } from '#src/tools/pageServers.ts';
import { ActivityIcon } from '#src/ui/activityIcon.tsx';
import { MarkPopover, type MarkAction } from '#src/ui/MarkPopover.tsx';
import type { TourKind } from '#src/ui/marksTour.ts';
import { STATE } from '#src/ui/taskLook.tsx';
import { onViewer } from '#src/ui/waitWords.ts';
import { useShownWaits } from '#src/ui/WaitsOn.tsx';

const Hand = STATE.waiting.icon;

/** The tasks waiting on the person, by title: only read while the popover is open. */
function YourTurnLine({ agent, name }: { agent: AgentView; name: string }) {
  const me = useMe();
  const mine = (waitsOf(agent) ?? []).filter((t) => onViewer(t, me));
  const shown = useShownWaits(agent.key, mine);
  const titles = shown.map((t) => t.title || `T${t.task}`).join(', ');
  return (
    <>
      {name} is waiting for you on {mine.length} {mine.length === 1 ? 'task' : 'tasks'}
      {titles ? `: ${titles}` : ''}.
    </>
  );
}

const TOUR_ACTS: Activity[] = ['working', 'resting', 'asleep', 'you', 'error'];

const LINES: Partial<Record<Activity, (name: string) => string>> = {
  asleep: (name) => `${name}'s session is closed. It wakes when a task reaches it.`,
  error: (name) => `${name} stopped while starting. The last lines it printed say why.`,
  resting: (name) => `${name} is idle: nothing is running now.`,
  waking: (name) => `${name} is starting.`,
  working: (name) => `${name} is working on its task now.`,
};

/** The state mark: your turn opens Requests, a stop shows the chat that says why, any other opens the chat. */
export function ActivityMark({ agent, act, mark }: { agent: AgentView; act: Activity; mark?: ReactNode }) {
  const open = useOpenTab();
  const name = useNameOf()(agent.key);
  const chat: MarkAction = { label: 'Open chat', icon: <MessageSquare />, run: () => open(chatOf(agent.key), 'here') };
  const action: MarkAction =
    act === 'you'
      ? { label: 'Open Requests', icon: <Hand />, primary: true, run: () => open('requests', 'here') }
      : act === 'error'
        ? { ...chat, label: 'Show why' }
        : chat;
  return (
    <MarkPopover
      mark={mark ?? <ActivityIcon act={act} cacheUntil={agent.cache_until} />}
      name={ACTIVITY_WORD[act]}
      action={action}
      tour={TOUR_ACTS.includes(act) ? (act as TourKind) : undefined}
    >
      {act === 'you' ? (
        <YourTurnLine agent={agent} name={name} />
      ) : agent.needs_you?.source === 'daemon' ? (
        `${name}: ${holdLine(agent)}`
      ) : (
        (LINES[act]?.(name) ?? `${name} is ${ACTIVITY_WORD[act].toLowerCase()}.`)
      )}
    </MarkPopover>
  );
}

/** The queued-tasks count in the trail. */
export function QueuedMark({ agent }: { agent: AgentView }) {
  const open = useOpenTab();
  const name = useNameOf()(agent.key);
  const n = queuedBehind(agent) ?? 0;
  return (
    <MarkPopover
      mark={
        <span className="flex items-center gap-0.5 text-xs text-muted tabular-nums">
          <ListChecks size={12} />
          {n}
        </span>
      }
      name="Tasks queued"
      tour="queued"
      action={{ label: 'Open its tasks', icon: <ListChecks />, run: () => open(withAgent('tasks', agent.key), 'here') }}
    >
      {name} has {n} {n === 1 ? 'task' : 'tasks'} queued behind the one it is on. It takes them one at a time.
    </MarkPopover>
  );
}

/** The server mark: the agent runs a page's server. */
export function ServerMark({ agent }: { agent: AgentView }) {
  const name = useNameOf()(agent.key);
  const n = pageServersOf(agent).length;
  return (
    <MarkPopover mark={<Server size={12} className="text-muted" />} name="Server" tour="server">
      {name} runs {n} {n === 1 ? 'server' : 'servers'} for a page.
    </MarkPopover>
  );
}

/** A screen the agent has open: a web page (globe) or its own screen. */
export function ScreenPopover({ agent, web }: { agent: AgentView; web: boolean }) {
  const name = useNameOf()(agent.key);
  return web ? (
    <MarkPopover mark={<Globe size={12} className="text-accent" />} name="Web page" tour="web">
      {name} is using a web page in a tab here.
    </MarkPopover>
  ) : (
    <MarkPopover mark={<Monitor size={12} className="text-accent" />} name="Screen" tour="screen">
      {name} has a screen open: a browser or a simulator.
    </MarkPopover>
  );
}
