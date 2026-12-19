// The project step: a folder on this Mac, a repository copied from GitHub, or an empty start; the last step makes the workspace from it.
import { useKept } from '@handline/app-react';
import { useRead, useRepos } from '@handline/app-data';
import { Check, Download, Folder, FolderOpen, Plus } from 'lucide-react';
import { baseName, tilde } from '#src/format/path.ts';
import { Installing, useInstall, useMissing } from '#src/install/install.tsx';
import { setPicked, usePicked, type Picked } from '#src/onboarding/data/picked.ts';
import { Choice, StepView, useStepNav } from '#src/onboarding/StepView.tsx';
import { checkName } from '#src/newTeam.ts';
import { useMasterWord } from '#src/connection/PlaceWord.tsx';
import { shell } from '#src/shell.ts';
import { Input } from '#src/ui/Field.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';

type Kind = Picked['kind'];

export function ProjectStep() {
  const nav = useStepNav();
  const was = usePicked();
  const recent = useRead('repos.recent', {});
  const place = useMasterWord();
  const repos = useRepos().data?.repos ?? [];
  const folders = [...repos.map((r) => ({ path: r.path, name: r.name })), ...(recent.data?.folders ?? [])];
  const [kind, setKind] = useKept<Kind>('onboarding:kind', was?.kind ?? 'folder');
  const [folder, setFolder] = useKept('onboarding:folder', was?.kind === 'folder' ? { path: was.path, name: was.name } : null);
  const [url, setUrl] = useKept('onboarding:url', was?.kind === 'clone' ? was.url : '');
  const [name, setName] = useKept('onboarding:name', was?.kind === 'empty' ? was.name : '');
  const sel = folder ?? folders[0] ?? null;
  const noGit = useMissing('git') !== null;
  const git = useInstall('git');
  const choose = shell()?.pickFolder;
  const other = () =>
    void choose?.().then(
      (r) => (r.ok ? r.path && setFolder({ path: r.path, name: baseName(r.path) }) : toastFailed('No folder', r.message)),
      (e: unknown) => toastFailed('No folder', e),
    );
  const named = checkName(name, []);
  const pick = pickOf(kind, { folder: sel, url: url.trim(), name: named.error ? '' : named.name });
  if (noGit)
    return (
      <StepView title="What will your agent work on?" primary={{ label: 'Install git', busy: git.running, onClick: git.start }}>
        <Installing tool="git" />
      </StepView>
    );
  return (
    <StepView
      title="What will your agent work on?"
      primary={{
        label: 'Next',
        disabled: !pick,
        onClick: () => {
          setPicked(pick);
          nav.next();
        },
      }}
    >
      <div role="radiogroup" className="flex flex-col gap-2">
        <Choice
          picked={kind === 'folder'}
          onPick={() => setKind('folder')}
          icon={<Folder />}
          name={`A folder on ${place.inline}`}
          note={sel && kind !== 'folder' ? tilde(sel.path) : undefined}
        >
          {recent.isPending && <Spinner size={14} className="text-muted" />}
          {folders.slice(0, 5).map((f) => (
            <button
              key={f.path}
              type="button"
              onClick={() => setFolder({ path: f.path, name: f.name })}
              className="flex items-center gap-2 text-left text-xs"
            >
              {sel?.path === f.path ? <Check size={12} className="text-accent" /> : <span className="size-3" />}
              <span className="w-28 shrink-0 truncate text-fg">{f.name}</span>
              <span className="min-w-0 flex-1 truncate font-mono text-muted">{tilde(f.path)}</span>
            </button>
          ))}
          {choose && (
            <button type="button" onClick={other} className="flex items-center gap-2 text-xs text-accent hover:underline">
              <FolderOpen size={12} />
              Other folder…
            </button>
          )}
        </Choice>
        <Choice picked={kind === 'clone'} onPick={() => setKind('clone')} icon={<Download />} name="Copy one from GitHub">
          <Input autoFocus value={url} onChange={(e) => setUrl(e.target.value)} placeholder="https://github.com/you/project.git" />
        </Choice>
        <Choice picked={kind === 'empty'} onPick={() => setKind('empty')} icon={<Plus />} name="Start empty">
          <Input autoFocus value={name} onChange={(e) => setName(e.target.value)} placeholder="Name" />
        </Choice>
      </div>
    </StepView>
  );
}

/** What Next keeps for the kind picked, or nothing while it is not filled in. */
function pickOf(kind: Kind, f: { folder: { path: string; name: string } | null; url: string; name: string }): Picked | null {
  if (kind === 'folder') return f.folder && { kind, ...f.folder };
  if (kind === 'clone') return f.url ? { kind, url: f.url } : null;
  return f.name ? { kind, name: f.name } : null;
}
