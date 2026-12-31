// A device too busy (its CPU limit or memory pressure), on its page: new sessions wait, and the agents that cannot start unfold under their workspaces.
import { useDirectory, useOwnerOf } from '@handline/app-data';
import { ChevronRight, Clock } from 'lucide-react';
import { useState } from 'react';
import { FaceName } from '#src/ui/Face.tsx';
import { Unfold } from '#src/ui/Grow.tsx';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { WorkspaceMark } from '#src/workspace/WorkspaceMark.tsx';

/** The agents grouped by their workspace, in the sidebar's order; an agent the directory does not list is left out. */
function useByWorkspace(keys: string[]) {
  const directory = useDirectory();
  const ownerOf = useOwnerOf();
  const agents = [...new Set(keys.map(ownerOf))];
  return directory.workspaces.flatMap((w) => {
    const mine = agents.filter((k) => directory.agents.find((a) => a.key === k)?.workspace === w.key);
    return mine.length > 0 ? [{ workspace: w, agents: mine }] : [];
  });
}

/** `why`: the daemon's words for which of the two it is. */
export function CpuWait({ why, agents: keys }: { why: string; agents: string[] }) {
  const [open, setOpen] = useState(false);
  const keep = useKeepPlace(open);
  const groups = useByWorkspace(keys);
  const total = groups.reduce((n, g) => n + g.agents.length, 0);
  return (
    <div data-blocker="load" className="flex flex-col text-sm">
      <div className="flex min-h-11 items-center gap-3 px-4">
        <Clock size={14} className="shrink-0 text-muted" />
        <span className="min-w-0 flex-1">
          {why} <span className="text-muted">· New sessions wait</span>
        </span>
        {total > 0 && (
          <button
            type="button"
            {...keep}
            aria-expanded={open}
            onClick={() => setOpen((v) => !v)}
            className="flex shrink-0 items-center gap-1 text-muted hover:text-fg"
          >
            {total} {total === 1 ? 'agent' : 'agents'} can&apos;t start
            <ChevronRight size={14} className={open ? 'rotate-90' : ''} />
          </button>
        )}
      </div>
      <Unfold open={open}>
        <div className="flex flex-col divide-y divide-border border-t border-border">
          {groups.map((g) => (
            <div key={g.workspace.key} className="flex gap-4 px-4 py-2">
              <span className="flex h-6 w-28 shrink-0 items-center gap-2 text-muted">
                <WorkspaceMark ws={g.workspace.key} name={g.workspace.name} />
                <span className="truncate">{g.workspace.name}</span>
                <span className="tabular-nums">{g.agents.length}</span>
              </span>
              <span className="flex min-w-0 flex-1 flex-wrap gap-x-4 gap-y-1">
                {g.agents.map((k) => (
                  <FaceName key={k} who={k} />
                ))}
              </span>
            </div>
          ))}
        </div>
      </Unfold>
    </div>
  );
}
