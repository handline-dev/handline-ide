// An agent's row in the sidebar and the rows of one list of them, which a drag reorders, and moves between a workspace's teams.
import { activityOf, queuedBehind } from '@handline/app-core/shared';
import { toolName, useNameOf, useRead } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import type { AgentView } from '@handline/client';
import { motion } from 'framer-motion';
import { ListChecks, Server } from 'lucide-react';
import { pageServersOf } from '#src/tools/pageServers.ts';
import { useState, type ComponentProps, type DragEvent, type ReactNode } from 'react';
import { AgentMenu } from '#src/AgentMenu.tsx';
import { JobList } from '#src/chat/agent/BackgroundItem.tsx';
import { holdLine, markActOf, waitsOf } from '#src/layout/agentList.ts';
import { chatOf } from '#src/layout/kinds.tsx';
import { useRest } from '@handline/app-react';
import { spring } from '#src/motion.ts';
import { DeviceLine } from '#src/settings/DeviceControls.tsx';
import { useAgentDevice } from '#src/settings/data/devices.ts';
import { RunsLine } from '#src/sidebar/RunsLine.tsx';
import { BesideCount, BesideList, ScreenMark, type Merged } from '#src/sidebar/Beside.tsx';
import { markOf, Row } from '#src/sidebar/Row.tsx';
import { drag, endDrag, startDrag } from '#src/sidebar/Section.tsx';
import { ActivityIcon } from '#src/ui/activityIcon.tsx';
import { DropArea } from '#src/ui/dropTarget.tsx';
import { HoverCard } from '#src/ui/HoverCard.tsx';
import { ToolLogo } from '#src/ui/ToolLogo.tsx';
import { Linked } from '#src/ui/Markdown.tsx';
import { WaitsRows } from '#src/ui/WaitsOn.tsx';

/** A failed start, or an agent that cannot go on until someone acts: the row keeps its words. */
const needsYou = (a: AgentView) => ['error', 'you'].includes(activityOf(a));

/** Why the agent waits or is held, in one line: the row leaves it out. */
function RowWhy({ agent }: { agent: Merged }) {
  const waits = waitsOf(agent);
  const hold = holdLine(agent);
  if (!waits && !hold) return null;
  return (
    <div className="px-1 py-0.5 text-xs text-muted">{waits ? <WaitsRows agent={agent.key} tasks={waits} /> : <Linked text={hold!} />}</div>
  );
}

/** Resting on an agent's row shows what the row leaves out, its tasks, its device (when there are several) and what runs behind it. */
function AgentRowCard({ agent, children }: { agent: Merged; children: ReactNode }) {
  const device = useAgentDevice(agent.key);
  const jobs = agent.background ?? [];
  const tasks = !!agent.task || !!agent.beside?.length;
  const why = !!waitsOf(agent) || !!holdLine(agent);
  const runs = !!agent.model || !!agent.account;
  const bare = ![why, tasks, !!device, runs, jobs.length > 0].some(Boolean);
  const rule = '-mx-1 mt-1 border-t border-border px-1 pt-1';
  return (
    <HoverCard side="right" off={bare} trigger={<div>{children}</div>}>
      <RowWhy agent={agent} />
      {tasks && (
        <div className={why ? rule : undefined}>
          <BesideList agent={agent} />
        </div>
      )}
      {(device || jobs.length > 0 || runs) && (
        <div className={why || tasks ? rule : undefined}>
          <RunsLine agent={agent} />
          {device && <DeviceLine device={device} />}
          {jobs.length > 0 && <JobList jobs={jobs} />}
        </div>
      )}
    </HoverCard>
  );
}

export type Pick = {
  /** The agents on screen (every pane's shown tab), each marked as picked. */
  shown: string[];
  /** The one the focused pane shows. */
  here?: string;
  onSelect: (name: string) => void;
};

/** An agent's row: its mark, and its name muted once its prompt cache has ended. One that waits on a login of the person's own is muted
 *  with that tool's mark; its chat says what to connect. */
function AgentRow({ agent, ...row }: { agent: Merged } & Omit<ComponentProps<typeof Row>, 'mark' | 'dim' | 'menu'>) {
  const me = useMe();
  const moving = !!useRead('workspaces.list', {}).data?.workspaces.find((w) => w.key === agent.workspace)?.moving;
  const act = markActOf(agent, me);
  const dim = useRest(act, agent.cache_until) === 'asleep';
  const tool = agent.needs_login?.vendor;
  const mark = tool ? (
    <span className="text-muted" role="img" aria-label={`Needs your ${toolName(tool)} account`}>
      <ToolLogo tool={tool} size={14} />
    </span>
  ) : (
    <ActivityIcon act={act} cacheUntil={agent.cache_until} />
  );
  if (moving) return <Row {...row} menu={false} trail="waits" dim />;
  return <Row {...row} menu={false} mark={mark} dim={dim || !!tool} />;
}

/** The rows of one list. `onMove(names)` hears its new order after a drag within it; `onTake(name, names)`, with `scope`, a row dragged in
 *  from another list of the same workspace (another team) and the order with it. */
export function AgentRows({
  agents,
  pick,
  onMove,
  here,
  scope,
  onTake,
}: {
  agents: Merged[];
  pick: Pick;
  onMove: (names: string[]) => void;
  here?: string;
  scope?: string;
  onTake?: (name: string, names: string[]) => void;
}) {
  // A workspace's section (`here`) names its agents as that workspace does; Pinned, which mixes workspaces, as from outside.
  const nameOf = useNameOf(here);
  const names = agents.map((a) => a.key);
  const group = names.join('|');
  const [line, setLine] = useState<{ at: string; after: boolean } | null>(null);
  const [held, setHeld] = useState<string | null>(null);
  // A row dropped into another list is gone from this one with no dragend.
  if (held && !names.includes(held)) setHeld(null);
  const takes = () => !!drag.current && (drag.current.group === group || (!!onTake && !!scope && drag.current.scope === scope));
  const drop = (target: string, after: boolean) => {
    const d = drag.current;
    if (!d || !takes() || d.name === target) return;
    const rest = names.filter((n) => n !== d.name);
    const i = rest.indexOf(target) + (after ? 1 : 0);
    const order = [...rest.slice(0, i), d.name, ...rest.slice(i)];
    if (d.group === group) onMove(order);
    else {
      endDrag();
      onTake?.(d.name, order);
    }
  };
  return agents.map((agent) => {
    const opens = chatOf(agent.key);
    const pickUp = (e: DragEvent<HTMLDivElement>) => {
      e.stopPropagation();
      startDrag({ name: agent.key, group, scope });
      setHeld(agent.key);
    };
    const letGo = () => {
      endDrag();
      setHeld(null);
      setLine(null);
    };
    const showDropLine = (e: DragEvent<Element>) => {
      e.stopPropagation();
      const r = e.currentTarget.getBoundingClientRect();
      setLine({ at: agent.key, after: e.clientY > r.top + Math.min(r.height, 32) / 2 });
    };
    const dropAgent = (e: DragEvent<HTMLDivElement> | DragEvent<Element>) => {
      e.stopPropagation();
      drop(agent.key, line?.after ?? false);
    };
    return (
      <motion.div key={agent.key} data-agent={agent.key} layout="position" layoutId={`agent-row-${agent.key}`} transition={spring}>
        <DropArea
          className={`relative flex flex-col transition-opacity ${held === agent.key ? 'opacity-45' : ''}`}
          onDragStart={pickUp}
          onDragEnd={letGo}
          accepts={takes}
          onOver={showDropLine}
          onLeave={() => setLine((l) => (l?.at === agent.key ? null : l))}
          onDrop={dropAgent}
        >
          {line?.at === agent.key && (
            <span
              className={`pointer-events-none absolute inset-x-1 h-0.5 rounded-full bg-accent ${line.after ? '-bottom-1' : '-top-1'}`}
            />
          )}
          <AgentMenu agent={agent} opens={opens} onShow={() => pick.onSelect(agent.key)}>
            <AgentRowCard agent={agent}>
              <AgentRow
                agent={agent}
                opens={opens}
                title={nameOf(agent.key)}
                selected={markOf(pick.shown, pick.here, agent.key)}
                onShow={() => pick.onSelect(agent.key)}
                // One line with its task counts: why it waits is in the hover card, but for a problem that needs the person.
                trail={
                  <span className="flex items-center gap-1.5">
                    {(queuedBehind(agent) ?? 0) > 0 && (
                      <span className="flex items-center gap-0.5" title="tasks waiting">
                        <ListChecks size={12} />
                        {queuedBehind(agent)}
                      </span>
                    )}
                    {!!agent.beside?.length && <BesideCount n={agent.beside.length} />}
                    {pageServersOf(agent).length > 0 && <Server size={12} className="text-muted" aria-label="runs a server" />}
                    <ScreenMark agent={agent} />
                  </span>
                }
                note={needsYou(agent) ? holdLine(agent) : undefined}
                unread={agent.founder_unread ?? 0}
              />
            </AgentRowCard>
          </AgentMenu>
        </DropArea>
      </motion.div>
    );
  });
}
