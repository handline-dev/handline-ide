// Requests' top line, which does not scroll: the workspace filter at the left, Select (Done, while selecting) at the right.
import { Check, ChevronDown, ListChecks } from 'lucide-react';
import type { PendingRequest, RequestsViewRow } from '@handline/client';
import { useAgents, useRead } from '@handline/app-data';
import { usePersisted } from '#src/persist/kv.ts';
import { usePick } from '#src/requests/RowMenu.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';

/** The workspace an agent is in, '' when it is not known: the filter keeps rows it cannot place only under All workspaces. */
export function useWorkspaceOf(): (agent: string | null | undefined) => string {
  const agents = useAgents().data?.agents;
  return (agent) => (agent ? (agents?.find((a) => a.key === agent)?.workspace ?? '') : '');
}

export function TopRow({ workspace, setWorkspace }: { workspace: string; setWorkspace: (key: string) => void }) {
  const pick = usePick();
  const workspaces = useRead('workspaces.list', {}).data?.workspaces ?? [];
  const name = workspaces.find((w) => w.key === workspace)?.name;
  return (
    <div className="flex min-h-10 shrink-0 items-center justify-between gap-2 border-b border-border px-2">
      <Menu
        trigger={
          <Button variant="ghost" aria-label="Filter by workspace">
            {name ?? 'All workspaces'}
            <ChevronDown />
          </Button>
        }
      >
        <MenuItem icon={workspace === '' ? <Check size={14} /> : undefined} onClick={() => setWorkspace('')}>
          All workspaces
        </MenuItem>
        {workspaces.map((w) => (
          <MenuItem key={w.key} icon={workspace === w.key ? <Check size={14} /> : undefined} onClick={() => setWorkspace(w.key)}>
            {w.name}
          </MenuItem>
        ))}
      </Menu>
      {pick && (
        <Button variant="ghost" icon={pick.selecting ? <Check /> : <ListChecks />} onClick={() => pick.setSelecting(!pick.selecting)}>
          {pick.selecting ? 'Done' : 'Select'}
        </Button>
      )}
    </div>
  );
}

/** The workspace filter: the one picked (kept), and which rows it lets through. A request's row carries its own workspace from the
 * daemon (its task's, else its asker's); an open request is placed by its owner, else the agent that opened it. */
export function useWorkspaceFilter() {
  const [workspace, setWorkspace] = usePersisted('requests/workspace', '');
  const workspaceOf = useWorkspaceOf();
  return {
    workspace,
    setWorkspace,
    inWorkspace: (agent: string | null | undefined) => !workspace || workspaceOf(agent) === workspace,
    inWorkspaceRow: (p: PendingRequest) => !workspace || (p as RequestsViewRow).workspace === workspace,
    inWorkspaceTask: (t: { to: string | null; from: string | null }) =>
      !workspace || (workspaceOf(t.to) || workspaceOf(t.from)) === workspace,
  };
}
