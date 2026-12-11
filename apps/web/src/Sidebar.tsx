import { SidebarSkeleton } from '#src/ui/AppSkeleton.tsx';
import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { byWorkspace, pressChevron, pressMark, queuedBehind, type GroupView } from '@handline/app-core/shared';
import { useAgents, useDirectory, useNameOf, useNav } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import { AgentMenu } from '#src/AgentMenu.tsx';
import { newAgent } from '#src/NewAgent.tsx';
import { newWorkspace } from '#src/NewWorkspace.tsx';
import { nav, useCanGo } from '#src/layout/nav.ts';
import { askFocus } from '#src/chat/focusAsked.ts';
import { WorkspaceContextMenu, WorkspaceMore } from '#src/workspace/WorkspaceMenu.tsx';
import type { AgentView, Workspace } from '@handline/client';
import { JobList } from '#src/chat/agent/BackgroundItem.tsx';
import { HoverCard } from '#src/ui/HoverCard.tsx';
import { Linked } from '#src/ui/Markdown.tsx';
import { BesideCount, BesideList, ScreenMark, useWithSeats, type Merged } from '#src/sidebar/Beside.tsx';
import { DeviceLine } from '#src/settings/DeviceControls.tsx';
import { useAgentDevice } from '#src/settings/data/devices.ts';
import { ActivityIcon } from '#src/ui/activityIcon.tsx';
import { ChevronLeft, ChevronRight, ListChecks, Pin, Plus, PanelLeft } from 'lucide-react';
import { InCluster, spaceOf, splitSpace, useJoined, type Joined } from '#src/connection/clusters.tsx';
import { ClusterWord } from '#src/connection/ClusterWord.tsx';
import { useRef, useState, type ComponentProps, type ReactNode, type DragEvent } from 'react';
import { AnimatePresence, motion } from 'framer-motion';
import { spring } from '#src/motion.ts';
import { activityOf, holdLine, markActOf, ordered, splitPinned, waitsOf } from '#src/layout/agentList.ts';
import { useRest } from '#src/layout/useRest.ts';
import { WaitsLine } from '#src/ui/WaitsOn.tsx';
import { chatOf, footerPages, sidebarPages, workspaceOf } from '#src/layout/kinds.tsx';
import { useRequestsUnseen, useTurnCount } from '#src/requests/shared.tsx';
import { UnreadDot } from '#src/ui/Dot.tsx';
import { markOf, Row } from '#src/sidebar/Row.tsx';
import { SearchRow } from '#src/palette/SearchRow.tsx';
import { FoldMarks, matchesFilter, UnreadList, useGroupFilters, type GroupFilter } from '#src/sidebar/Unread.tsx';
import { AgentsHeading } from '#src/sidebar/AgentsHeading.tsx';
import { drag, Section } from '#src/sidebar/Section.tsx';
import { WorkspaceMark } from '#src/workspace/WorkspaceMark.tsx';
import { WorkspaceMachine } from '#src/sidebar/WorkspaceMachine.tsx';
import { SetupCard } from '#src/onboarding/SetupCard.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { useScrollFade } from '#src/ui/ScrollFade.tsx';
import { DropArea } from '#src/ui/dropTarget.tsx';
import { useKeptScroll } from '#src/ui/keptScroll.ts';

/** Top-left controls: collapse the sidebar, back, forward. They stay put when the sidebar is collapsed. */
export function SidebarControls({ onToggle }: { onToggle: () => void }) {
  const can = useCanGo();
  return (
    <div className="flex items-center gap-0.5">
      <IconButton label="Toggle sidebar" onClick={onToggle}>
        <PanelLeft size={16} />
      </IconButton>
      <IconButton label="Back" disabled={!can.back} onClick={nav.back}>
        <ChevronLeft size={16} />
      </IconButton>
      <IconButton label="Forward" disabled={!can.forward} onClick={nav.forward}>
        <ChevronRight size={16} />
      </IconButton>
    </div>
  );
}

export const sidebarWidth = { min: 180, max: 480, initial: 240 };

/** A failed start, or an agent that cannot go on until someone acts: the row keeps its words. */
const needsYou = (a: AgentView) => ['error', 'you'].includes(activityOf(a));

/** Why the agent waits or is held, in one line: the row leaves it out. */
function RowWhy({ agent }: { agent: Merged }) {
  const waits = waitsOf(agent);
  const hold = holdLine(agent);
  if (!waits && !hold) return null;
  return <div className="px-1 py-0.5 text-xs text-muted">{waits ? <WaitsLine w={waits} short /> : <Linked text={hold!} />}</div>;
}

/** Resting on an agent's row shows what the row leaves out, its tasks, its device (when there are several) and what runs behind it. */
function AgentRowCard({ agent, children }: { agent: Merged; children: ReactNode }) {
  const device = useAgentDevice(agent.key);
  const jobs = agent.background ?? [];
  const tasks = !!agent.task || !!agent.beside?.length;
  const why = !!waitsOf(agent) || !!holdLine(agent);
  const rule = '-mx-1 mt-1 border-t border-border px-1 pt-1';
  return (
    <HoverCard side="right" off={!why && !tasks && !device && jobs.length === 0} trigger={<div>{children}</div>}>
      <RowWhy agent={agent} />
      {tasks && (
        <div className={why ? rule : undefined}>
          <BesideList agent={agent} />
        </div>
      )}
      {(device || jobs.length > 0) && (
        <div className={why || tasks ? rule : undefined}>
          {device && <DeviceLine device={device} />}
          {jobs.length > 0 && <JobList jobs={jobs} />}
        </div>
      )}
    </HoverCard>
  );
}

type Pick = {
  /** The agents on screen (every pane's shown tab), each marked as picked. */
  shown: string[];
  /** The one the focused pane shows. */
  here?: string;
  onSelect: (name: string) => void;
};

/** An agent's row: its mark, and its name muted once its prompt cache has ended. */
function AgentRow({ agent, ...row }: { agent: Merged } & Omit<ComponentProps<typeof Row>, 'mark' | 'dim' | 'menu'>) {
  const me = useMe();
  const act = markActOf(agent, me);
  const dim = useRest(act, agent.cache_until) === 'asleep';
  return <Row {...row} menu={false} mark={<ActivityIcon act={act} cacheUntil={agent.cache_until} />} dim={dim} />;
}

/** The rows of one section. `onMove(names)` hears the section's new order after a drag within it. */
function AgentRows({ agents, pick, onMove, here }: { agents: Merged[]; pick: Pick; onMove: (names: string[]) => void; here?: string }) {
  // A workspace's section (`here`) names its agents as that workspace does; Pinned, which mixes workspaces, as from outside.
  const nameOf = useNameOf(here);
  const names = agents.map((a) => a.key);
  const group = names.join('|');
  const [line, setLine] = useState<{ at: string; after: boolean } | null>(null);
  const drop = (target: string, after: boolean) => {
    if (!drag.current || drag.current.group !== group || drag.current.name === target) return;
    const rest = names.filter((n) => n !== drag.current!.name);
    const i = rest.indexOf(target) + (after ? 1 : 0);
    onMove([...rest.slice(0, i), drag.current.name, ...rest.slice(i)]);
  };
  return agents.map((agent) => {
    const opens = chatOf(agent.key);
    const startDrag = (e: DragEvent<HTMLDivElement>) => {
      e.stopPropagation();
      drag.current = { name: agent.key, group };
    };
    const endDrag = () => {
      drag.current = null;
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
          className="relative flex flex-col"
          onDragStart={startDrag}
          onDragEnd={endDrag}
          accepts={() => drag.current?.group === group}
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

/** The agents in sections: Pinned (when any are), then a flat list per workspace. */
function Agents({ pick, onNew, joined }: { pick: Pick; onNew: (ws: Workspace) => void; joined?: Joined }) {
  const list = useAgents();
  const { nav, change, togglePin, toggleFold } = useNav();
  // Another cluster's workspaces carry its name, and no Pinned of their own.
  const word = joined && <ClusterWord cluster={joined} />;
  // A section's new order goes first in nav.order; the rest of the order stays as it was.
  const reorder = (names: string[]) => change({ order: [...names, ...nav.order.filter((n) => !names.includes(n))] });
  const all = useWithSeats(ordered(list.data?.agents ?? [], nav.order));
  const { pinned, rest } = joined ? { pinned: [], rest: all } : splitPinned(all, nav.pins);
  // A section per workspace. Until the list loads, one Agents section holds the loading rows; loaded with none, the heading above is the only one.
  const directory = useDirectory();
  const groups = byWorkspace(directory, rest);
  const sections = groups.length || joined || list.isSuccess ? groups : [{ workspace: null, agents: [] }];
  const { filters, set } = useGroupFilters();
  return (
    <AnimatePresence initial={false}>
      {pinned.length > 0 && (
        <Section key="pinned" title="Pinned" icon={<Pin size={12} />} accepts={(name) => !nav.pins.includes(name)} onAgentDrop={togglePin}>
          <AgentRows
            agents={pinned}
            pick={pick}
            onMove={(names) => change({ pins: [...names, ...nav.pins.filter((n) => !names.includes(n))] })}
          />
        </Section>
      )}
      {sections.map(({ workspace, agents }, i) => {
        const key = workspace?.key ?? '';
        const filter = filters[key];
        const folded = !!workspace && nav.folded.includes(key);
        // The chevron and the marks are one choice: a mark folds the full list away and shows only its agents.
        const apply = (next: GroupView<GroupFilter>) => {
          set(key, next.filter);
          if (workspace && next.folded !== folded) toggleFold(key);
        };
        return (
          <Section
            key={workspace?.key ?? ''}
            title={workspace?.name ?? 'Agents'}
            icon={workspace ? <WorkspaceMark ws={workspace.key} name={workspace.name} /> : undefined}
            // Dragging a pinned agent down here unpins it.
            accepts={(name) => nav.pins.includes(name)}
            onAgentDrop={togglePin}
            word={word || (workspace && <WorkspaceMachine ws={workspace.key} machine={workspace.machine} />)}
            folded={folded}
            shows={!!filter}
            // Open, its rows show each mark already: the marks stand only for a folded or filtered list.
            marks={
              (folded || !!filter) && (
                <FoldMarks agents={agents} filter={filter} folded={folded} onFilter={(f) => apply(pressMark({ folded, filter }, f))} />
              )
            }
            onFold={workspace ? () => apply(pressChevron({ folded, filter })) : undefined}
            opens={workspace ? workspaceOf(workspace.key) : undefined}
            around={
              workspace && !joined
                ? (h) => (
                    <WorkspaceContextMenu ws={workspace.key} onNew={() => onNew(workspace)}>
                      {h}
                    </WorkspaceContextMenu>
                  )
                : undefined
            }
            add={
              workspace &&
              !joined && (
                <IconButton label="New agent" className="size-6" onClick={() => onNew(workspace)}>
                  <Plus size={14} />
                </IconButton>
              )
            }
            action={
              workspace && (
                <span className="flex items-center">{!joined && <WorkspaceMore ws={workspace.key} onNew={() => onNew(workspace)} />}</span>
              )
            }
          >
            {i === 0 && list.isPending && (
              // Shaped like the rows to come: status dot, name, time.
              <div aria-busy className="flex animate-pulse flex-col gap-1">
                {[55, 45, 60, 50, 40].map((w, j) => (
                  <div key={j} className="flex h-7 items-center gap-1.5 px-2">
                    <span className="size-3 shrink-0 rounded-full bg-border" />
                    <span style={{ width: `${w}%` }} className="h-3 rounded bg-border" />
                    <span className="flex-1" />
                    <span className="h-2.5 w-6 rounded bg-border" />
                  </div>
                ))}
              </div>
            )}
            {i === 0 && list.isError && <LoadFailed what="Agents" retry={list.refetch} busy={list.isFetching} className="px-2" />}
            <AgentRows
              agents={filter ? agents.filter((a) => matchesFilter(a, filter)) : agents}
              pick={pick}
              onMove={reorder}
              here={workspace?.key}
            />
          </Section>
        );
      })}
    </AnimatePresence>
  );
}

/** A joined cluster's agents, in its own cluster, dimmed while it does not answer; picking one opens it there. */
function JoinedAgents({ joined, pick }: { joined: Joined; pick: Pick }) {
  const inIt: Pick = {
    shown: pick.shown.map(splitSpace).flatMap((h) => (h.cluster === joined.id ? [h.agent] : [])),
    here: pick.here && splitSpace(pick.here).cluster === joined.id ? splitSpace(pick.here).agent : undefined,
    onSelect: (name) => pick.onSelect(spaceOf(joined.id, name)),
  };
  return (
    <InCluster id={joined.id} dim>
      <Agents joined={joined} pick={inIt} onNew={(ws) => void newAgent(ws).then((name) => name && inIt.onSelect(name))} />
    </InCluster>
  );
}

/** The pages (Tasks, Requests), then the agents by workspace. Picking a page or an agent brings up its own
 * workspace; dragging one opens its chat as a tab in the current one. Width is set by the splitter (see App). */
export function Sidebar({
  width,
  onScreen,
  here,
  onSelectPage,
  onSelectAgent,
  ready = true,
}: {
  width: number;
  /** The agent and workspace lists have been read: until then a skeleton stands where the agents go, the pages drawn already. */
  ready?: boolean;
  /** What the panes show (agents' keys, pages' kinds): each is marked as picked. */
  onScreen: string[];
  /** What the focused pane shows. */
  here?: string;
  onSelectPage: (kind: string, title: string) => void;
  onSelectAgent: (name: string) => void;
}) {
  const joined = useJoined();
  const unreadOnly = useNav().nav.unread_only;
  // Only the agents scroll; the pages above and the buttons below stay put.
  const scroller = useRef<HTMLDivElement>(null);
  useKeptScroll(scroller, 'sidebar');
  const fade = useScrollFade(scroller);
  // An agent just made: its chat opens ready to type in, and its row is brought into sight.
  const openMade = (agent: string) => {
    askFocus(agent);
    onSelectAgent(agent);
    setTimeout(() => scroller.current?.querySelector(`[data-agent="${CSS.escape(agent)}"]`)?.scrollIntoView({ block: 'center' }));
  };
  return (
    <aside style={{ width }} className="flex min-h-0 flex-1 flex-col gap-4 bg-surface px-2 pb-2">
      <nav className="flex flex-col gap-0.5">
        <SearchRow />
        {sidebarPages.map((p) => (
          <Row
            key={p.kind}
            opens={p.kind}
            title={p.label}
            icon={p.icon}
            trail={p.kind === 'requests' ? <RequestsMark /> : undefined}
            selected={markOf(onScreen, here, p.kind)}
            onShow={() => onSelectPage(p.kind, p.label)}
          />
        ))}
      </nav>
      <div ref={scroller} style={fade} className="-mx-2 min-h-0 flex-1 overflow-y-auto px-2">
        <AgentsHeading />
        {!ready && <SidebarSkeleton />}
        {ready && unreadOnly && <UnreadList shown={onScreen} here={here} onSelect={onSelectAgent} />}
        {ready && !unreadOnly && (
          <>
            <Agents
              pick={{ shown: onScreen, here, onSelect: onSelectAgent }}
              onNew={(ws) => void newAgent(ws).then((name) => name && openMade(name))}
            />
            {joined.map((j) => (
              <JoinedAgents key={j.id} joined={j} pick={{ shown: onScreen, here, onSelect: onSelectAgent }} />
            ))}
          </>
        )}
      </div>
      {/* Below the scrolling list, so it is in sight however many agents there are. */}
      <button
        type="button"
        // eslint-disable-next-line actions/async-click -- the promise is the New workspace window's answer, not a call
        onClick={() => void newWorkspace().then((made) => made && openMade(made.lead))}
        className="-mx-2 -mt-4 flex h-9 shrink-0 items-center gap-1.5 border-t border-border px-4 text-left text-sm text-muted outline-none hover:text-fg focus-visible:text-fg"
      >
        <Plus size={14} />
        New workspace
      </button>
      <SetupCard />
      <nav className="mt-auto flex gap-0.5 border-t border-border pt-2">
        {footerPages.map((p) => (
          <IconButton key={p.kind} label={p.label} onClick={() => onSelectPage(p.kind, p.label)}>
            {p.icon}
          </IconButton>
        ))}
      </nav>
    </aside>
  );
}

/** Beside Requests: how many wait on the founder, and a dot for a finished one not yet opened. */
function RequestsMark() {
  const count = useTurnCount();
  const fresh = useRequestsUnseen();
  return (
    <span className="flex items-center gap-1.5 tabular-nums">
      {fresh && <UnreadDot label="new" />}
      {count > 0 && count}
    </span>
  );
}
