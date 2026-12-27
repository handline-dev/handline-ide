import { SidebarSkeleton } from '#src/ui/AppSkeleton.tsx';
import { WindowNumber } from '#src/ui/KeyCap.tsx';
import { HOME, WINDOW } from '#src/ui/windows.ts';
import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { byWorkspace, pressChevron, pressMark, type GroupView } from '@handline/app-core/shared';
import { useAgents, useDirectory, useNav } from '@handline/app-data';
import { newAgent } from '#src/NewAgent.tsx';
import { newWorkspace } from '#src/NewWorkspace.tsx';
import { nav, useCanGo } from '#src/layout/nav.ts';
import { askFocus } from '#src/chat/focusAsked.ts';
import { WorkspaceContextMenu, WorkspaceMore } from '#src/workspace/WorkspaceMenu.tsx';
import type { Workspace } from '@handline/client';
import { useWithSeats } from '#src/sidebar/Beside.tsx';
import { ChevronLeft, ChevronRight, Pin, Plus, PanelLeft } from 'lucide-react';
import { InCluster, spaceOf, splitSpace, useJoined, type Joined } from '#src/connection/clusters.tsx';
import { ClusterWord } from '#src/connection/ClusterWord.tsx';
import { useRef } from 'react';
import { AnimatePresence } from 'framer-motion';
import { ordered, splitPinned } from '#src/layout/agentList.ts';
import { footerPages, sidebarPages, workspaceOf } from '#src/layout/kinds.tsx';
import { useRequestsUnseen, useTurnCount } from '#src/requests/shared.tsx';
import { UnreadDot } from '#src/ui/Dot.tsx';
import { markOf, Row } from '#src/sidebar/Row.tsx';
import { SearchRow } from '#src/palette/SearchRow.tsx';
import { FoldMarks, matchesFilter, UnreadList, useGroupFilters, type GroupFilter } from '#src/sidebar/Unread.tsx';
import { AgentsHeading } from '#src/sidebar/AgentsHeading.tsx';
import { drag, Section, takeRow } from '#src/sidebar/Section.tsx';
import { useWorkspaceDrag } from '#src/sidebar/workspaceDrag.ts';
import { DropArea } from '#src/ui/dropTarget.tsx';
import { useFirstRunOpen } from '#src/onboarding/data/firstRun.ts';
import { useOnboardingOpen } from '#src/onboarding/data/progress.ts';
import { useTourStartOnce } from '#src/ui/marksTour.ts';
import { AgentRows, type Pick } from '#src/sidebar/AgentRows.tsx';
import { NoGroupDrop, GroupRows } from '#src/sidebar/Groups.tsx';
import { WorkspaceMark } from '#src/workspace/WorkspaceMark.tsx';
import { seekInTown } from '#src/town/mode.tsx';
import { failedMove, MoveFailedLine, MoveFailedMark, MovingBar, MovingWord } from '#src/workspace/MoveStatus.tsx';
import { WorkspaceMachine } from '#src/sidebar/WorkspaceMachine.tsx';
import { GetStarted } from '#src/onboarding/GetStarted.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { useScrollFade } from '#src/ui/ScrollFade.tsx';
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

/** The agents in sections: Pinned (when any are), then a flat list per workspace. */
function Agents({ pick, onNew, joined }: { pick: Pick; onNew: (ws: Workspace) => void; joined?: Joined }) {
  const list = useAgents();
  // The marks' tour starts by itself once, when the first run is over and the list shows.
  const firstRun = useFirstRunOpen();
  const onboarding = useOnboardingOpen();
  useTourStartOnce({ ready: list.isSuccess && !firstRun && !onboarding });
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
  const placing = useWorkspaceDrag(
    groups.flatMap((g) => g.workspace?.key ?? []),
    directory.workspaces.map((w) => w.key),
    (keys) => change({ workspace_order: keys }),
  );
  return (
    <>
      <AnimatePresence initial={false}>
        {pinned.length > 0 && (
          <Section
            key="pinned"
            title="Pinned"
            icon={<Pin size={12} />}
            accepts={(name) => !nav.pins.includes(name)}
            onAgentDrop={togglePin}
          >
            <AgentRows
              agents={pinned}
              pick={pick}
              onMove={(names) => change({ pins: [...names, ...nav.pins.filter((n) => !names.includes(n))] })}
            />
          </Section>
        )}
      </AnimatePresence>
      {/* One area, not a workspace each: a pinned agent dropped anywhere in it goes back to its own workspace. */}
      <DropArea
        accepts={() => !joined && !!drag.current && nav.pins.includes(drag.current.name)}
        onDrop={() => togglePin(takeRow())}
        className="-mx-2 px-2 transition-colors data-over:bg-selected"
      >
        <AnimatePresence initial={false}>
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
                placing={workspace && !joined ? placing(key) : undefined}
                word={
                  word ||
                  (workspace &&
                    (workspace.moving ? (
                      <MovingWord ws={workspace} />
                    ) : failedMove(workspace) ? (
                      <MoveFailedMark ws={workspace} />
                    ) : (
                      <WorkspaceMachine machine={workspace.machine} />
                    )))
                }
                under={workspace?.moving ? <MovingBar ws={workspace} /> : workspace ? <MoveFailedLine ws={workspace} /> : undefined}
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
                // Town, next shown, opens at its building.
                onOpen={workspace ? () => seekInTown(spaceOf(joined?.id ?? '', workspace.key)) : undefined}
                around={
                  workspace && !joined
                    ? (h) => (
                        <WorkspaceContextMenu ws={workspace.key} onNew={() => onNew(workspace)}>
                          <NoGroupDrop ws={workspace} agents={agents} onMove={reorder}>
                            {h}
                          </NoGroupDrop>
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
                    <span className="flex items-center">
                      {!joined && <WorkspaceMore ws={workspace.key} onNew={() => onNew(workspace)} />}
                    </span>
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
                {workspace && !joined ? (
                  <GroupRows
                    ws={workspace}
                    agents={filter ? agents.filter((a) => matchesFilter(a, filter)) : agents}
                    pick={pick}
                    onMove={reorder}
                  />
                ) : (
                  <AgentRows
                    agents={filter ? agents.filter((a) => matchesFilter(a, filter)) : agents}
                    pick={pick}
                    onMove={reorder}
                    here={workspace?.key}
                  />
                )}
              </Section>
            );
          })}
        </AnimatePresence>
      </DropArea>
    </>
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
  const agents = useAgents();
  const none = agents.isSuccess && !agents.data.agents.length && !joined.length;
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
    <aside style={{ width }} {...{ [WINDOW]: HOME }} className="relative flex min-h-0 flex-1 flex-col gap-4 bg-surface px-2 pb-2">
      <span className="absolute right-2 bottom-2">
        <WindowNumber />
      </span>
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
        {ready && none && <p className="px-2 py-1 text-sm text-muted">None yet</p>}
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
        className="-mt-2 -mb-2 flex h-7 shrink-0 items-center gap-1.5 px-2 text-left text-sm text-muted outline-none hover:text-fg focus-visible:text-fg"
      >
        <Plus size={14} />
        New workspace
      </button>
      <GetStarted />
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
