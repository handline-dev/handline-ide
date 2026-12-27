// Someone on their own, with no team yet: the main pane asks what the team will work on. A recent folder on this Mac, one chosen, a
// repository copied from GitHub or an empty start; Start makes the workspace and its lead, whose chat then opens (FirstStart.tsx).
import { useRead, useWrite } from '@handline/app-data';
import { useKept } from '@handline/app-react';
import { ArrowRight, Download, Folder, GitBranch, Plus } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { useMasterWord } from '#src/connection/PlaceWord.tsx';
import { baseName } from '#src/format/path.ts';
import { Installing, useInstall, useMissing } from '#src/install/install.tsx';
import { repoName } from '#src/NewWorkspace.tsx';
import { checkName, freeName } from '#src/newTeam.ts';
import { clonedPath, keepCloned, setStarting, useStarting } from '#src/onboarding/data/starting.ts';
import { CarryStep, type Carry } from '#src/onboarding/CarryStep.tsx';
import { workspaceNameOf } from '#src/onboarding/firstTask.ts';
import { StepHead } from '#src/onboarding/FirstRun.tsx';
import { shell } from '#src/shell.ts';
import { Button } from '#src/ui/Button.tsx';
import { Input } from '#src/ui/Field.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { useTakenNames } from '#src/workspace/NameStep.tsx';

/** How many recent folders the pane offers. */
const SHOWN = 4;

type Pick = { kind: 'folder'; path: string } | { kind: 'clone' } | { kind: 'empty' };
type Folder = { path: string; name: string; sessions: number };

/** `onLater`: leaves the pane when git is missing, so the app is not held until it is installed. */
export function FolderStart({ onLater }: { onLater?: () => void }) {
  const recent = useRead('repos.recent', {});
  const place = useMasterWord();
  const [chosen, setChosen] = useState<Folder[]>([]);
  const folders: Folder[] = [
    ...chosen,
    ...(recent.data?.folders ?? []).map((f) => ({ path: f.path, name: f.name, sessions: f.sessions_30d })),
  ]
    .filter((f, i, all) => all.findIndex((x) => x.path === f.path) === i)
    .slice(0, SHOWN);
  const [pick, setPick] = useState<Pick | null>(null);
  // The first folder is the one picked until the person picks another.
  const at: Pick | null = pick ?? (folders[0] ? { kind: 'folder', path: folders[0].path } : null);
  const [url, setUrl] = useKept('first-start:url', '');
  const [name, setName] = useKept('first-start:name', '');
  const start = useFirstStart();
  const noGit = useMissing('git') !== null;
  const git = useInstall('git');
  const choose = shell()?.pickFolder;
  const other = () =>
    void choose?.().then(
      (r) => {
        if (!r.ok) return toastFailed('No folder', r.message);
        if (!r.path) return;
        const path = r.path;
        setChosen((was) => [{ path, name: baseName(path), sessions: 0 }, ...was]);
        setPick({ kind: 'folder', path });
      },
      (e: unknown) => toastFailed('No folder', e),
    );
  const named = checkName(name, []);
  const ready = at?.kind === 'folder' || (at?.kind === 'clone' && !!url.trim()) || (at?.kind === 'empty' && !named.error && !!name.trim());
  // A folder's chats are offered before it starts; a folder with none to carry starts at once.
  const [carrying, setCarrying] = useState<Folder | null>(null);
  const go = () => {
    if (!at || !ready) return;
    if (at.kind === 'folder')
      setCarrying(folders.find((f) => f.path === at.path) ?? { path: at.path, name: baseName(at.path), sessions: 0 });
    else if (at.kind === 'clone') start.go({ kind: 'clone', url: url.trim() });
    else start.go({ kind: 'empty', name: named.name });
  };
  const skipChats = () => {
    setCarrying(null);
    if (carrying) start.go({ kind: 'folder', path: carrying.path });
  };
  if (carrying)
    return (
      <CarryStep
        path={carrying.path}
        name={carrying.name}
        busy={start.busy}
        onBack={() => setCarrying(null)}
        onSkip={skipChats}
        onGo={(carry) => start.go({ kind: 'folder', path: carrying.path, ...(carry ? { carry } : {}) })}
      />
    );
  if (noGit)
    return (
      <Pane>
        <StepHead title="What will your team work on?" />
        <Installing tool="git" />
        <Button variant="primary" size="lg" icon={<Download />} className="w-full" busy={git.running} onClick={git.start}>
          Install git
        </Button>
        {onLater && (
          <Button variant="ghost" onClick={onLater}>
            Not now
          </Button>
        )}
      </Pane>
    );
  return (
    <Pane>
      <StepHead title="What will your team work on?" line={folders.length ? `Recent folders on ${place.inline}` : undefined} />
      {recent.isPending && <Spinner size={16} className="text-muted" />}
      <div role="radiogroup" aria-label="Folder" className="flex w-full flex-col gap-2">
        {folders.map((f) => (
          <Option
            key={f.path}
            on={at?.kind === 'folder' && at.path === f.path}
            onPick={() => setPick({ kind: 'folder', path: f.path })}
            icon={<Folder />}
            aside={f.sessions ? `${f.sessions} ${f.sessions === 1 ? 'chat' : 'chats'}` : undefined}
          >
            {f.name}
          </Option>
        ))}
        {choose && (
          <button
            type="button"
            onClick={other}
            className="flex h-11 w-full items-center gap-3 rounded-md border border-dashed border-border px-3 text-left text-sm text-muted outline-none hover:border-muted hover:text-fg focus-visible:ring-2 focus-visible:ring-accent [&>svg]:size-4 [&>svg]:shrink-0"
          >
            <Folder />
            Choose a folder
          </button>
        )}
        <Way on={at?.kind === 'clone'} onPick={() => setPick({ kind: 'clone' })} icon={<GitBranch />}>
          Copy from GitHub
        </Way>
        <Way on={at?.kind === 'empty'} onPick={() => setPick({ kind: 'empty' })} icon={<Plus />}>
          Start empty
        </Way>
        {at?.kind === 'clone' && (
          <Input
            autoFocus
            aria-label="Repository"
            value={url}
            onChange={(e) => setUrl(e.target.value)}
            placeholder="https://github.com/you/project.git"
          />
        )}
        {at?.kind === 'empty' && (
          <Input autoFocus aria-label="Name" value={name} onChange={(e) => setName(e.target.value)} placeholder="Name" />
        )}
      </div>
      <Button variant="primary" size="lg" icon={<ArrowRight />} iconEnd className="w-full" busy={start.busy} disabled={!ready} onClick={go}>
        Start
      </Button>
    </Pane>
  );
}

function Pane({ children }: { children: ReactNode }) {
  return <div className="m-auto flex w-full max-w-md flex-col items-center gap-4 overflow-y-auto px-6 py-8">{children}</div>;
}

function Option({
  on,
  onPick,
  icon,
  aside,
  children,
}: {
  on: boolean;
  onPick: () => void;
  icon: ReactNode;
  aside?: string;
  children: ReactNode;
}) {
  return (
    <button
      type="button"
      role="radio"
      aria-checked={on}
      onClick={onPick}
      className={`flex h-11 w-full items-center gap-3 rounded-md border px-3 text-left text-sm outline-none focus-visible:ring-2 focus-visible:ring-accent [&>svg]:size-4 [&>svg]:shrink-0 ${
        on ? 'border-accent' : 'border-border hover:border-muted'
      }`}
    >
      {icon}
      <span className="min-w-0 flex-1 truncate">{children}</span>
      {aside && <span className="shrink-0 text-xs text-muted">{aside}</span>}
    </button>
  );
}

/** A way to start that is not a folder: a row under Choose a folder, accent-bordered while it is the one picked. */
function Way({ on, onPick, icon, children }: { on: boolean; onPick: () => void; icon: ReactNode; children: ReactNode }) {
  return (
    <button
      type="button"
      aria-pressed={on}
      onClick={onPick}
      className={`flex h-11 w-full items-center gap-3 rounded-md border px-3 text-left text-sm outline-none focus-visible:ring-2 focus-visible:ring-accent [&>svg]:size-4 [&>svg]:shrink-0 ${
        on ? 'border-accent text-fg' : 'border-border text-muted hover:border-muted hover:text-fg'
      }`}
    >
      {icon}
      {children}
    </button>
  );
}

type Start = { kind: 'folder'; path: string; carry?: Carry } | { kind: 'clone'; url: string } | { kind: 'empty'; name: string };

/** Makes the one workspace from what was picked; FirstStart opens its lead's chat once it is up. Busy from the press until then. */
function useFirstStart() {
  const create = useWrite('workspace.create');
  const clone = useWrite('folder.clone');
  const taken = useTakenNames();
  const busy = !!useStarting();
  const folderOf = async (s: Start) => {
    if (s.kind !== 'clone') return s.kind === 'folder' ? s.path : undefined;
    const done = clonedPath(s.url);
    if (done) return done;
    const { path } = (await clone.mutateAsync({ url: s.url })) as { path: string };
    keepCloned(s.url, path);
    return path;
  };
  const baseOf = (s: Start) =>
    s.kind === 'folder' ? workspaceNameOf(baseName(s.path)) : s.kind === 'clone' ? workspaceNameOf(repoName(s.url)) : s.name;
  // Promises, not mutate's callbacks: each step follows the one before even once the pane is gone.
  const go = (s: Start) => {
    if (busy) return;
    const name = freeName(baseOf(s), taken);
    setStarting({ operation: null, task: '' });
    void folderOf(s)
      .then((folder) =>
        create.mutateAsync({ name, ...(folder ? { folder } : {}), ...(s.kind === 'folder' && s.carry ? { carry: s.carry } : {}) }),
      )
      .then(
        (r) => setStarting({ operation: (r as { operation: string }).operation, task: '' }),
        () => setStarting(null), // the write's own toast says why
      );
  };
  return { go, busy };
}
