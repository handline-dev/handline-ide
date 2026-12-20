// The project step: a folder on this Mac, a repository copied from GitHub, or an empty start; the last step makes the workspace from it.
import { useKept } from '@handline/app-react';
import { useRead, useRepos } from '@handline/app-data';
import { Download, Folder, FolderOpen, Plus } from 'lucide-react';
import { baseName } from '#src/format/path.ts';
import { Installing, useInstall, useMissing } from '#src/install/install.tsx';
import { setPicked, usePicked, type Picked, type PickedFolder } from '#src/onboarding/data/picked.ts';
import { FolderRow, type Offered } from '#src/onboarding/FolderRow.tsx';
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
  const offered: Offered[] = [
    ...repos.map((r) => ({ path: r.path, name: r.name, sessions: 0, picked: true, setup: null })),
    ...(recent.data?.folders ?? []).map((f) => ({
      path: f.path,
      name: f.name,
      sessions: f.sessions_30d,
      picked: f.picked,
      setup: f.setup,
    })),
  ];
  const [kind, setKind] = useKept<Kind>('onboarding:kind', was?.kind ?? 'folder');
  // The folders and Setup lines the person flipped from how they came: a folder ticked at first, a Setup ticked with its folder.
  const [flipped, setFlipped] = useKept<string[]>('onboarding:folders', []);
  const [others, setOthers] = useKept<{ path: string; name: string }[]>('onboarding:other', []);
  const rows: Offered[] = [
    ...offered,
    ...others.filter((o) => !offered.some((f) => f.path === o.path)).map((o) => ({ ...o, sessions: 0, picked: true, setup: null })),
  ];
  const flip = (key: string) => setFlipped(flipped.includes(key) ? flipped.filter((x) => x !== key) : [...flipped, key]);
  const ticked = (f: Offered) => f.picked !== flipped.includes(f.path);
  const setupTicked = (f: Offered) => ticked(f) && !!f.setup && !f.setup.saved && !flipped.includes(`setup:${f.path}`);
  const folders: PickedFolder[] = rows.filter(ticked).map((f) => ({
    path: f.path,
    name: f.name,
    ...(setupTicked(f) && f.setup && { setup: { script: f.setup.script, copy: f.setup.copy } }),
  }));
  const [url, setUrl] = useKept('onboarding:url', was?.kind === 'clone' ? was.url : '');
  const [name, setName] = useKept('onboarding:name', was?.kind === 'empty' ? was.name : '');
  const noGit = useMissing('git') !== null;
  const git = useInstall('git');
  const choose = shell()?.pickFolder;
  // One already offered is ticked where it is; a new one is added once.
  const chooseOther = (path: string) => {
    const there = rows.find((f) => f.path === path);
    if (!there) setOthers([...others, { path, name: baseName(path) }]);
    else if (!ticked(there)) flip(path);
  };
  const other = () =>
    void choose?.().then(
      (r) => (r.ok ? r.path && chooseOther(r.path) : toastFailed('No folder', r.message)),
      (e: unknown) => toastFailed('No folder', e),
    );
  const named = checkName(name, []);
  const pick = pickOf(kind, { folders, url: url.trim(), name: named.error ? '' : named.name });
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
          note={folders.length && kind !== 'folder' ? folders.map((f) => f.name).join(', ') : undefined}
        >
          {recent.isPending && <Spinner size={14} className="text-muted" />}
          {rows.slice(0, 12).map((f, i) => (
            <FolderRow
              key={f.path}
              folder={f}
              gap={i > 0 && rows[i - 1].sessions > 0 && f.sessions === 0}
              ticked={ticked(f)}
              setupTicked={setupTicked(f)}
              onTick={() => flip(f.path)}
              onSetup={() => flip(`setup:${f.path}`)}
            />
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
function pickOf(kind: Kind, f: { folders: PickedFolder[]; url: string; name: string }): Picked | null {
  if (kind === 'folder') return f.folders.length ? { kind, folders: f.folders } : null;
  if (kind === 'clone') return f.url ? { kind, url: f.url } : null;
  return f.name ? { kind, name: f.name } : null;
}
