// A workspace's folders: each with its git or plain mark, the default tagged, the agents working in it, its worktree setup and
// worktrees, a remove on hover; Add folder at the end.
import { useKept } from '@handline/app-react';
import { useAgents, useNameOf, useRead, useRepos, useWrite } from '@handline/app-data';
import { Folder, FolderPlus, GitBranch, Plus, X } from 'lucide-react';
import { Spinner } from '#src/ui/Loading.tsx';
import { useState, type KeyboardEvent } from 'react';
import { Button } from '#src/ui/Button.tsx';
import { Input } from '#src/ui/Field.tsx';
import { shell } from '#src/shell.ts';
import { Unfold } from '#src/ui/Grow.tsx';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { ProjectSetup, setupSummary } from '#src/settings/ProjectSetup.tsx';
import { ProjectWorktrees } from '#src/settings/ProjectWorktrees.tsx';

/** The last row of a folder list: Add folder, by the system's folder chooser (a typed path in a browser). `onAdded` hears the path once
 * the workspace has it. A row, not a form, so it can sit inside another form; `row` is its button's size and look in its list. */
export function AddFolder({
  wsKey,
  onAdded,
  row = 'h-9 px-3 hover:bg-hover focus-visible:bg-hover',
}: {
  wsKey: string;
  onAdded?: (path: string) => void;
  row?: string;
}) {
  const set = useWrite('workspace.set');
  const [typing, setTyping] = useKept<string | null>(`add-folder:${wsKey}`, null);
  const send = (path: string) =>
    set.mutate(
      { workspace: wsKey, add_folder: path },
      {
        onSuccess: () => {
          setTyping(null);
          onAdded?.(path);
        },
      },
    );
  const add = async () => {
    const pick = shell()?.pickFolder;
    if (!pick) return setTyping('');
    // A chooser that fails falls back to typing the path.
    const r = await pick().catch(() => null);
    if (r?.ok && r.path) send(r.path);
    else if (!r?.ok) setTyping('');
  };
  const addFolderOnEnter = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'Enter') {
      e.preventDefault();
      if (typing?.trim()) send(typing.trim());
    }
  };
  return (
    <>
      {typing === null ? (
        <button
          type="button"
          onClick={() => void add()}
          disabled={set.isPending}
          className={`flex items-center gap-2 text-left text-sm text-muted outline-none hover:text-fg ${row}`}
        >
          {set.isPending ? <Spinner className="shrink-0" /> : <FolderPlus size={14} className="shrink-0" />}
          Add folder
        </button>
      ) : (
        <div className="flex items-center gap-2 px-2 py-1">
          <Input
            autoFocus
            value={typing}
            onChange={(e) => setTyping(e.target.value)}
            onKeyDown={addFolderOnEnter}
            placeholder="/path/to/folder"
            className="flex-1"
          />
          <Button variant="primary" icon={<Plus />} disabled={!typing.trim()} busy={set.isPending} onClick={() => send(typing.trim())}>
            Add
          </Button>
        </div>
      )}
    </>
  );
}

/** A folder's row start: a git or plain-folder mark, its name, and Default on the default one. */
export function FolderName({ folder: d }: { folder: { name: string; git: boolean; default: boolean } }) {
  const Mark = d.git ? GitBranch : Folder;
  return (
    <>
      <Mark size={14} className="shrink-0 text-muted" aria-label={d.git ? 'git' : 'folder'} />
      <span className="min-w-0 truncate">{d.name}</span>
      {d.default && <span className="shrink-0 rounded bg-hover px-1.5 text-xs text-muted">Default</span>}
    </>
  );
}

export function Folders({ wsKey }: { wsKey: string }) {
  // Read live, so an added or removed folder shows at once.
  const ws = useRead('workspaces.list', {}).data?.workspaces.find((w) => w.key === wsKey);
  const set = useWrite('workspace.set');
  const nameOf = useNameOf();
  const agents = useAgents().data?.agents ?? [];
  const repos = useRepos().data?.repos ?? [];
  const [editing, setEditing] = useState<string | null>(null);
  const keep = useKeepPlace([editing]);
  // An agent with no folder works in the default.
  const workingIn = (path: string, isDefault: boolean) =>
    agents.filter((a) => a.workspace === wsKey && (a.folder ?? (isDefault ? path : null)) === path);
  if (!ws) return null;
  return (
    <div className="flex flex-col text-sm">
      {ws.folders.map((d) => {
        const here = workingIn(d.path, d.default);
        const remove = () => set.mutate({ workspace: ws.key, remove_folder: d.path });
        const repo = repos.find((r) => r.path === d.path);
        const open = editing === d.path;
        return (
          <div key={d.path} className="flex flex-col border-b border-border">
            <div title={d.path} className="group flex min-h-11 items-center gap-2 py-1.5">
              <FolderName folder={d} />
              <span className="min-w-0 flex-1 truncate text-right text-xs text-muted">{here.map((a) => nameOf(a.key)).join(', ')}</span>
              {repo && (
                <span className={`shrink-0 text-xs ${repo.setup.last && !repo.setup.last.ok ? 'text-danger' : 'text-muted'}`}>
                  {setupSummary(repo.setup)}
                </span>
              )}
              {repo && (
                <Button
                  size="sm"
                  aria-label={`Setup for ${d.name}`}
                  {...keep}
                  aria-expanded={open}
                  onClick={() => setEditing(open ? null : d.path)}
                >
                  Setup…
                </Button>
              )}
              <button
                type="button"
                aria-label={`Remove ${d.name}`}
                disabled={here.length > 0}
                onClick={remove}
                className="grid size-6 shrink-0 place-items-center rounded text-muted opacity-0 outline-none group-hover:opacity-100 hover:bg-hover hover:text-fg focus-visible:opacity-100 disabled:invisible"
              >
                <X size={14} />
              </button>
            </div>
            {repo && (
              <Unfold open={open}>
                <div className="flex flex-col gap-3 pb-3">
                  <ProjectSetup repo={repo} close={() => setEditing(null)} />
                  <ProjectWorktrees repo={repo} />
                </div>
              </Unfold>
            )}
          </div>
        );
      })}
      <AddFolder wsKey={ws.key} row="min-h-11 border-b border-border focus-visible:text-fg" />
    </div>
  );
}
