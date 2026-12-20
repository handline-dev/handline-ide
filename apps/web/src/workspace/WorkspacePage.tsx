// A workspace's page: its name (renamed in place) and actions, then two tabs: Overview (its team with what each works on, and what waits
// on you) and Settings (its secrets, rules and folders). The tab shown is in the tab's address, so a link opens it.
import { useAgents, useRead, useRequests } from '@handline/app-data';
import type { Workspace } from '@handline/client';
import { LayoutDashboard, Plus, Settings } from 'lucide-react';
import { useContext, useState, type ReactNode } from 'react';
import { workspacePageOf } from '#src/layout/address.ts';
import { TabRoute } from '#src/layout/openTab.tsx';
import { WorkspaceSettingsBody } from '#src/settings/WorkspaceSettings.tsx';
import { PageTabs } from '#src/ui/PageTabs.tsx';
import { ShowWorkspaceTab } from '#src/workspace/WorkspaceMenu.tsx';
import { newAgent } from '#src/NewAgent.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { PickProvider } from '#src/requests/RowMenu.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { TurnLine } from '#src/requests/rows.tsx';
import { Page } from '#src/ui/Page.tsx';
import { Team } from '#src/workspace/Team.tsx';
import { GrowList, Unfold } from '#src/ui/Grow.tsx';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';
import { WorkspaceTitle } from '#src/workspace/WorkspaceTitle.tsx';

/** Needs you shows the oldest few; the rest are in Requests. */
const SHOWN = 5;

function AllRequests({ more }: { more: number }) {
  const open = useOpenable('requests');
  return (
    <button type="button" {...open} className="self-start py-2 text-sm text-accent outline-none hover:underline focus-visible:underline">
      {more} more in Requests
    </button>
  );
}

function Heading({ children, n, action }: { children: ReactNode; n: number; action?: ReactNode }) {
  return (
    <div className="sticky top-0 z-10 flex items-center gap-2 bg-bg py-2">
      <h2 className="text-sm font-medium text-fg">
        {children} <span className="font-normal text-muted tabular-nums">{n}</span>
      </h2>
      {action}
    </div>
  );
}

function Overview({ ws }: { ws: Workspace }) {
  const agents = (useAgents().data?.agents ?? []).filter((a) => a.workspace === ws.key);
  const requests = useRequests();
  const needs = requests.turn.filter((p) => p.workspace === ws.key).sort((a, b) => a.last_at.localeCompare(b.last_at));
  const n = requests.workspaces[ws.key] ?? 0;
  return (
    <div className="flex flex-col gap-6">
      <section>
        <Heading
          n={agents.length}
          action={
            <IconButton size="sm" label="New agent" onClick={() => void newAgent(ws)}>
              <Plus size={14} />
            </IconButton>
          }
        >
          Agents
        </Heading>
        <Team ws={ws} agents={agents} />
      </section>
      <section>
        <Heading n={n}>Your turn</Heading>
        <PickProvider>
          <div className="flex flex-col text-sm">
            <GrowList>
              {needs.slice(0, SHOWN).map((p) => (
                <TurnLine key={`${p.source ?? ''}:${p.id ?? p.task ?? p.items[0]}`} p={p} />
              ))}
            </GrowList>
            {n > SHOWN && <AllRequests more={n - SHOWN} />}
          </div>
        </PickProvider>
        <Unfold open={!needs.length}>
          <p className="py-2 text-sm text-muted">Nothing for you here</p>
        </Unfold>
      </section>
    </div>
  );
}

type Shown = 'overview' | 'settings';

const TABS = [
  { key: 'overview' as const, label: 'Overview', icon: <LayoutDashboard size={14} /> },
  { key: 'settings' as const, label: 'Settings', icon: <Settings size={14} /> },
];

/** `tab`: the one the address names; without an address to keep it in (a Town window) the page keeps it itself. */
export function WorkspacePage({ ws, tab: routed = 'overview' }: { ws: string; tab?: Shown }) {
  const route = useContext(TabRoute);
  const [own, setOwn] = useState(routed);
  const tab = route ? routed : own;
  const show = (t: Shown) => (route ? route(workspacePageOf(ws, t)) : setOwn(t));
  const list = useRead('workspaces.list', {}).data;
  const w = list?.workspaces.find((x) => x.key === ws);
  if (!list) return null;
  if (!w) return <p className="p-6 text-sm text-muted">Workspace not found</p>;
  return (
    <ScrollFade keep={`ws:${ws}`} className="h-full w-full">
      <Page className="flex flex-col gap-4 pt-3 pb-8">
        <ShowWorkspaceTab.Provider value={{ ws, show }}>
          <WorkspaceTitle ws={ws} name={w.name} />
        </ShowWorkspaceTab.Provider>
        <PageTabs tabs={TABS} shown={tab} onShow={show} />
        {tab === 'settings' ? <WorkspaceSettingsBody ws={ws} /> : <Overview ws={w} />}
      </Page>
    </ScrollFade>
  );
}
