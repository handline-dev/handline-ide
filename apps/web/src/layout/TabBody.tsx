// What a tab shows, by what it opens: a tab bar's body (Workspace.tsx), and the town's nearby window, which shows one thing with no tabs.
import { Chat } from '#src/chat/Chat.tsx';
import { LocatedTab } from '#src/chat/Located.tsx';
import { Changes } from '#src/changes/Changes.tsx';
import { TabScope } from '#src/connection/clusters.tsx';
import { viewOf } from '#src/persist/tabState.ts';
import { mountKey, workspaceTab } from '#src/layout/address.ts';
import { labelOf, opened, ownedBy, shellHandle } from '#src/layout/kinds.tsx';
import { LeaveTab, PaneOpen, TabRoute, type Open } from '#src/layout/openTab.tsx';
import { PageTab } from '#src/layout/pageTab.tsx';
import type { Tab } from '#src/layout/tree.ts';
import { ProposalView } from '#src/requests/ProposalView.tsx';
import { AgentPage } from '#src/settings/AgentPage.tsx';
import { AttachedTab } from '#src/tools/AttachedTab.tsx';
import { DocTab } from '#src/tools/DocTab.tsx';
import { FileTab } from '#src/viewer/FileTab.tsx';
import { MarkdownTab } from '#src/tools/MarkdownTab.tsx';
import { TaskTab } from '#src/tools/TaskTab.tsx';
import { CodeTab } from '#src/tools/TaskCode.tsx';
import { TasksTab } from '#src/tools/TasksTab.tsx';
import { AnyShellTab, TerminalTab } from '#src/tools/TerminalTab.tsx';
import { ScreenTab } from '#src/tools/ScreenTab.tsx';
import { TextTab } from '#src/tools/TextTab.tsx';
import { WebTab } from '#src/tools/WebTab.tsx';
import { HungTab } from '#src/town/mode.tsx';
import { Boundary, brokenView } from '#src/ui/Boundary.tsx';
import { WorkspacePage } from '#src/workspace/WorkspacePage.tsx';

/** `tab` in `cluster` (tabIn has taken the cluster off what it opens); `who` the agent it draws with; `onOpen` opens what it links to,
 *  `onChoose` puts something else in the tab itself (a plan's own steps), `onLeave` leaves the tab (a diff whose comments went). */
export function TabBody({
  tab: current,
  cluster,
  who,
  onOpen,
  onChoose,
  onClearRunning,
  onLeave,
}: {
  tab: Tab | undefined;
  cluster: string;
  who: string | null;
  onOpen: Open;
  onChoose: (opens: string, title: string, how?: { replace?: boolean }) => void;
  onClearRunning?: () => void;
  onLeave: () => void;
}) {
  const own = ownedBy(current?.opens ?? '');
  const shown = own?.kind ?? current?.opens;
  return (
    <Boundary key={`${current?.id}:${mountKey(current?.opens)}`} loading={null} failed={brokenView('This tab')}>
      <TabScope view={viewOf(current, cluster)} cluster={cluster}>
        <TabRoute.Provider value={(opens, how) => onChoose(opens, labelOf(opens), how)}>
          <PaneOpen.Provider value={onOpen}>
            {current?.opens?.startsWith('chat:') && <Chat key={current.opens} agent={current.opens.slice(5)} />}
            {shown === 'diff' && who && (
              <LeaveTab.Provider value={onLeave}>
                <Changes key={who} agent={who} />
              </LeaveTab.Provider>
            )}
            {shown === 'shell' && who && <TerminalTab key={who} agent={who} />}
            {shown === 'screen' && who && <ScreenTab key={who} agent={who} />}
            {shellHandle(shown ?? '') && <AnyShellTab key={current!.id} agent={own ? who : null} handle={shellHandle(shown!)!} />}
            {shown === 'markdown' && who && <MarkdownTab key={current!.id} agent={who} tab={current!.id} />}
            {current?.opens === 'web' && <WebTab key={current.id} tab={current.id} agent={who} />}
            {current?.opens?.startsWith('web:') && (
              <WebTab
                key={current.id}
                tab={current.id}
                agent={who}
                start={current.opens.slice(4)}
                opened={current.from}
                running={current.running}
                onClearRunning={onClearRunning}
              />
            )}
            {current?.opens?.startsWith('task:') && <TaskTab key={current.opens} id={Number(current.opens.slice(5))} />}
            {current?.opens?.startsWith('msg:') && <LocatedTab key={current.opens} request={Number(current.opens.slice(4))} />}
            <PageTab opens={current?.opens} />
            {current?.opens?.startsWith('code:') && (
              <LeaveTab.Provider value={onLeave}>
                <CodeTab key={current.opens} id={Number(current.opens.slice(5))} />
              </LeaveTab.Provider>
            )}
            {shown?.startsWith('file:') && <FileTab key={current!.id} agent={own ? who : null} tab={current!.id} link={shown.slice(5)} />}
            {current?.opens?.startsWith('text:') && <TextTab key={current.opens} id={current.opens.slice(5)} />}
            {current?.opens?.startsWith('proposal:') && <ProposalView key={current.opens} id={Number(current.opens.slice(9))} />}
            {current?.opens?.startsWith('doc:') && <DocTab key={current.opens} at={current.opens.slice(4)} />}
            {current?.opens?.startsWith('attached:') && <AttachedTab key={current.opens} at={current.opens.slice(9)} />}
            {current?.opens?.startsWith('hung:') && <HungTab key={current.opens} at={current.opens.slice(5)} />}
            {opened(current?.opens ?? '', 'agent') && <AgentPage key={current!.opens} agent={opened(current!.opens!, 'agent')!} />}
            {opened(current?.opens ?? '', 'ws') && (
              <WorkspacePage key={mountKey(current!.opens)} ws={opened(current!.opens!, 'ws')!} tab={workspaceTab(current!.opens!)} />
            )}
            {shown === 'tasks' && <TasksTab key={own ? who : undefined} agent={own ? who : null} named={!!own} />}
          </PaneOpen.Provider>
        </TabRoute.Provider>
      </TabScope>
    </Boundary>
  );
}
