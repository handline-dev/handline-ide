// A workspace at a glance: its name (renamed in place) and actions, its team with what each works on, and what waits on you; its folders
// and rules are in Settings > Workspaces.
import { useAgents, useRead } from '@handline/app-data';
import type { PendingRequest, Workspace } from '@handline/client';
import { Plus } from 'lucide-react';
import type { ReactNode } from 'react';
import { newAgent } from '#src/NewAgent.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { PickProvider } from '#src/requests/RowMenu.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { TurnLine } from '#src/requests/rows.tsx';
import { Page } from '#src/ui/Page.tsx';
import { Team } from '#src/workspace/Team.tsx';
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
  const lead = ws.lead ?? undefined;
  const keys = new Set(agents.map((a) => a.key));
  const needs = (useRead('requests.pending', {}).data?.answer ?? [])
    .filter((p: PendingRequest) => p.agent && keys.has(p.agent))
    .sort((a, b) => a.last_at.localeCompare(b.last_at));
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
          Team
        </Heading>
        <Team agents={agents} lead={lead} />
      </section>
      <section>
        <Heading n={needs.length}>Needs you, oldest first</Heading>
        {needs.length ? (
          <PickProvider>
            <div className="flex flex-col text-sm">
              {needs.slice(0, SHOWN).map((p) => (
                <TurnLine key={`${p.task}:${p.id}`} p={p} />
              ))}
              {needs.length > SHOWN && <AllRequests more={needs.length - SHOWN} />}
            </div>
          </PickProvider>
        ) : (
          <p className="py-2 text-sm text-muted">Nothing waits on you here.</p>
        )}
      </section>
    </div>
  );
}

export function WorkspacePage({ ws }: { ws: string }) {
  const list = useRead('workspaces.list', {}).data;
  const w = list?.workspaces.find((x) => x.key === ws);
  if (!list) return null;
  if (!w) return <p className="p-6 text-sm text-muted">This workspace is gone.</p>;
  return (
    <ScrollFade keep={`ws:${ws}`} className="h-full w-full">
      <Page className="flex flex-col gap-4 pt-3 pb-8">
        <WorkspaceTitle ws={ws} name={w.name} />
        <Overview ws={w} />
      </Page>
    </ScrollFade>
  );
}
