// Settings > Projects: the git folders agents work in, each with its worktree setup, and the ones found on this Mac. A project is listed once an agent works in it, so every way to add one starts an agent.
import { baseName } from '#src/format/path.ts';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { Unfold } from '#src/ui/Grow.tsx';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { useRead, useRepos, useWrite } from '@handline/app-data';
import { Check, FolderGit2, Link, Plus } from 'lucide-react';
import { useState, type ReactNode, type SubmitEvent } from 'react';
import { NeedsGit, useMissing } from '#src/install/install.tsx';
import { workspaceNameOf } from '#src/onboarding/firstTask.ts';
import { Block } from '#src/settings/Meter.tsx';
import { ProjectWorktrees, WorktreeSleep } from '#src/settings/ProjectWorktrees.tsx';
import { ProjectSetup, setupSummary } from '#src/settings/ProjectSetup.tsx';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';
import { shell } from '#src/shell.ts';
import { Button } from '#src/ui/Button.tsx';
import { Field, Input } from '#src/ui/Field.tsx';
import { useMasterWord } from '#src/connection/PlaceWord.tsx';

/** Makes a workspace on `path` and starts its lead there, which is what makes it a project. */
function useStartIn() {
  const create = useWrite('workspace.create');
  return {
    pending: create.isPending,
    /** The folder the call now running adds. */
    adding: create.isPending ? (create.variables?.folder ?? null) : null,
    start: (path: string) =>
      create.mutate({ name: workspaceNameOf(baseName(path)), folder: path }, { onError: (e) => toastFailed('Not added', e) }),
  };
}

export function ProjectsTab() {
  const repos = useRepos();
  const recent = useRead('repos.recent', {});
  const open = repos.data?.repos ?? [];
  const found = (recent.data?.folders ?? []).filter((f) => !open.some((r) => r.path === f.path));
  const here = useStartIn();
  const mac = useMasterWord();
  const noGit = useMissing('git') !== null;
  const [mode, setMode] = useState<'folder' | 'clone' | 'new' | null>(null);
  const [editing, setEditing] = useState<string | null>(null);
  const keep = useKeepPlace([editing, mode]);
  return (
    <SettingsPage keep="settings-projects" title="Folders">
      <Block title="Added" note={open.length ? undefined : 'None yet.'}>
        {open.map((r) => (
          <div key={r.path} data-repo={r.path} className="flex flex-col gap-2 border-b border-border py-1.5">
            <div className="flex min-h-8 items-center gap-3 text-sm">
              <FolderGit2 size={14} className="shrink-0 text-muted" />
              <span className="font-medium text-fg">{r.name}</span>
              <span className="min-w-0 flex-1 truncate text-xs text-muted">{r.path}</span>
              <span className={`text-xs ${r.setup.last && !r.setup.last.ok ? 'text-danger' : 'text-muted'}`}>{setupSummary(r.setup)}</span>
              <Button
                size="sm"
                aria-label={`Setup for ${r.name}`}
                {...keep}
                aria-expanded={editing === r.path}
                onClick={() => setEditing(editing === r.path ? null : r.path)}
              >
                Setup…
              </Button>
            </div>
            <Unfold open={editing === r.path}>
              <ProjectSetup repo={r} close={() => setEditing(null)} />
              <ProjectWorktrees repo={r} />
            </Unfold>
          </div>
        ))}
      </Block>
      <WorktreeSleep />
      {found.length > 0 && !noGit && (
        <Block title={`Found on ${mac.inline}`}>
          {found.map((f) => (
            <div key={f.path} data-found={f.path} className="flex min-h-11 items-center gap-3 border-b border-border py-1.5 text-sm">
              <FolderGit2 size={14} className="shrink-0 text-muted" />
              <span className="font-medium text-fg">{f.name}</span>
              <span className="min-w-0 flex-1 truncate text-xs text-muted">{f.path}</span>
              <Button size="sm" busy={here.adding === f.path} disabled={here.pending} onClick={() => here.start(f.path)}>
                Add
              </Button>
            </div>
          ))}
        </Block>
      )}
      <Block title="Other ways to add">
        <NeedsGit>
          <div className="flex flex-wrap gap-2">
            <Button {...keep} aria-expanded={mode === 'folder'} onClick={() => setMode('folder')}>
              <FolderGit2 size={14} />
              Browse folder…
            </Button>
            <Button {...keep} aria-expanded={mode === 'clone'} onClick={() => setMode('clone')}>
              <Link size={14} />
              Clone from URL…
            </Button>
            <Button {...keep} aria-expanded={mode === 'new'} onClick={() => setMode('new')}>
              <Plus size={14} />
              Create new…
            </Button>
          </div>
          {mode === 'folder' && <FolderForm key="folder" />}
          {mode === 'new' && <FolderForm key="new" init />}
          {mode === 'clone' && <CloneForm />}
        </NeedsGit>
      </Block>
    </SettingsPage>
  );
}

function Form({ children, onSubmit, busy, word }: { children: ReactNode; onSubmit: () => void; busy: boolean; word: string }) {
  const submitProject = (e: SubmitEvent<HTMLFormElement>) => {
    e.preventDefault();
    onSubmit();
  };
  return (
    <form className="flex flex-col gap-2" onSubmit={submitProject}>
      {children}
      <div className="flex items-center gap-3">
        <Button type="submit" variant="primary" icon={<Check />} disabled={busy}>
          {busy ? 'Working…' : word}
        </Button>
      </div>
    </form>
  );
}

/** A folder on this Mac, chosen or typed: used as it is, or with `init` made a git repository first (a first commit of what it holds). */
function FolderForm({ init }: { init?: boolean }) {
  const [path, setPath] = useState('');
  const make = useWrite('folder.init');
  const here = useStartIn();
  const pick = shell()?.pickFolder;
  const go = async () => {
    const p = path.trim();
    if (!p) return;
    if (init) {
      try {
        await make.mutateAsync({ path: p });
      } catch (e) {
        return void toastFailed('Not added', e);
      }
    }
    here.start(p);
  };
  const pickFolder = () =>
    void pick?.().then(
      (r) => r.ok && r.path && setPath(r.path),
      () => {},
    );
  return (
    <Form onSubmit={() => void go()} busy={make.isPending || here.pending || !path.trim()} word={init ? 'Start git and add' : 'Add'}>
      <div className="flex items-end gap-2">
        <Field label={init ? 'Folder to start from' : 'Folder'}>
          <Input value={path} placeholder="/path/to/project" onChange={(e) => setPath(e.target.value)} />
        </Field>
        {pick && <Button onClick={pickFolder}>Choose…</Button>}
      </div>
    </Form>
  );
}

function CloneForm() {
  const [url, setUrl] = useState('');
  const [path, setPath] = useState('');
  const clone = useWrite('folder.clone');
  const here = useStartIn();
  const submit = () =>
    clone.mutate(
      { url: url.trim(), ...(path.trim() ? { path: path.trim() } : {}) },
      { onSuccess: (r) => here.start((r as { path: string }).path), onError: (e) => toastFailed('Not cloned', e) },
    );
  return (
    <Form onSubmit={submit} busy={clone.isPending || here.pending || !url.trim()} word="Clone and add">
      <Field label="Repository address">
        <Input value={url} placeholder="https://github.com/you/project.git" onChange={(e) => setUrl(e.target.value)} />
      </Field>
      <Field label="Into folder">
        <Input value={path} placeholder="/path/to/new/folder" onChange={(e) => setPath(e.target.value)} />
      </Field>
    </Form>
  );
}
