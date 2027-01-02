import { baseName } from '#src/format/path.ts';
import { useKept } from '@handline/app-react';
import { useRead, useRepos } from '@handline/app-data';
import { ArrowRight, FolderGit2, FolderOpen, GitBranch, Plus } from 'lucide-react';
import { useMasterWord } from '#src/connection/PlaceWord.tsx';
import { useState, type ReactNode, type SubmitEvent } from 'react';
import { Button } from '#src/ui/Button.tsx';
import { Field, Input } from '#src/ui/Field.tsx';
import { openModal, type Close } from '#src/ui/modal.tsx';
import { StepModal, StepPart } from '#src/ui/StepModal.tsx';
import { shell } from '#src/shell.ts';
import { workspaceNameOf } from '#src/onboarding/firstTask.ts';
import { NeedsGit } from '#src/install/install.tsx';
import { CarryStep, type Carry } from '#src/onboarding/CarryStep.tsx';
import { NameStep, type Draft, type Made } from '#src/workspace/NameStep.tsx';

/** A folder's workspace name, from its last part, as onboarding names it. */
export const nameOf = (folder: string) => workspaceNameOf(baseName(folder));

/** Back at the left and Next at the right, in the stepped modal's footer. */
function Footer({ back, ready, next }: { back: () => void; ready: boolean; next: () => void }) {
  return (
    <>
      <Button onClick={back}>Back</Button>
      <span className="flex-1" />
      <Button variant="primary" icon={<ArrowRight />} iconEnd disabled={!ready} onClick={next}>
        Next
      </Button>
    </>
  );
}

/** Where no folder picker is (a browser): the folder typed. */
function Typed({ go, back }: { go: (folder: string) => void; back: () => void }) {
  const [folder, setFolder] = useKept('new-workspace:folder', '');
  const ready = !!folder.trim();
  const submitFolder = (e: SubmitEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (ready) go(folder.trim());
  };
  return (
    <StepPart footer={<Footer back={back} ready={ready} next={() => go(folder.trim())} />}>
      <form className="flex flex-col gap-3" onSubmit={submitFolder}>
        <Field label="Folder">
          <Input autoFocus value={folder} onChange={(e) => setFolder(e.target.value)} placeholder="/path/to/folder" />
        </Field>
      </form>
    </StepPart>
  );
}

/** Clone: the repository's address; it is cloned on the machine the name step picks, and the team is made on it. */
function Clone({ go, back }: { go: (url: string) => void; back: () => void }) {
  const [url, setUrl] = useKept('new-workspace:url', '');
  // The form of a repository address, as git takes it: https, ssh or git, or user@host:path.
  const form = /^(https?|ssh|git):\/\/\S+$|^[\w.-]+@[\w.-]+:\S+$/;
  const looksRight = form.test(url.trim());
  const ready = looksRight;
  const submitClone = (e: SubmitEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (ready) go(url.trim());
  };
  return (
    <StepPart footer={<Footer back={back} ready={ready} next={() => go(url.trim())} />}>
      <form className="flex flex-col gap-3" onSubmit={submitClone}>
        <Field label="Link" error={url.trim() && !looksRight ? "That isn't a repository link" : undefined}>
          <Input autoFocus value={url} onChange={(e) => setUrl(e.target.value)} placeholder="https://github.com/you/project.git" />
        </Field>
      </form>
    </StepPart>
  );
}

/** The folder name git clone gives a repository: its address's last part less .git. */
export const repoName = (url: string) =>
  url
    .replace(/\/+$/, '')
    .replace(/\.git$/, '')
    .split(/[/:]/)
    .pop() ?? '';

/** A way to bring in a project, as a row: its icon, then its words. */
function Way({ icon, word, onClick }: { icon: ReactNode; word: string; onClick: () => void }) {
  return (
    <button
      type="button"
      onClick={onClick}
      className="flex h-10 items-center justify-center gap-2 rounded-lg border border-border text-sm hover:bg-hover/30"
    >
      <span className="text-muted">{icon}</span>
      {word}
    </button>
  );
}

/** Git folders found on this Mac that no workspace holds yet, one press each. */
function Found({ pick }: { pick: (folder: string) => void }) {
  const held = useRepos().data?.repos ?? [];
  const found = (useRead('repos.recent', {}).data?.folders ?? []).filter((f) => !held.some((r) => r.path === f.path));
  const mac = useMasterWord();
  if (!found.length) return null;
  return (
    <section className="flex flex-col">
      <h3 className="pb-1 text-xs font-medium text-muted">Found on {mac.inline}</h3>
      {found.map((f) => (
        <button
          key={f.path}
          type="button"
          data-found={f.path}
          onClick={() => pick(f.path)}
          className="flex min-h-9 items-center gap-2 border-b border-border text-left text-sm hover:text-fg"
        >
          <FolderGit2 size={14} className="shrink-0 text-muted" />
          <span className="font-medium text-fg">{f.name}</span>
          <span className="min-w-0 flex-1 truncate text-xs text-muted">{f.path}</span>
          <ArrowRight size={14} className="shrink-0 text-muted" />
        </button>
      ))}
    </section>
  );
}

type Page =
  | { kind: 'choose' }
  | { kind: 'type' }
  | { kind: 'clone' }
  | { kind: 'carry'; folder: string; skipped?: boolean }
  | { kind: 'name'; draft: Draft };

/** A new team: a folder, a repository or an empty start, then its name is asked, offered from that. One stepped modal; Back pops a page. */
function Start({ title, close }: { title: string; close: Close<Made> }) {
  const [trail, setTrail] = useState<Page[]>([{ kind: 'choose' }]);
  const push = (page: Page) => setTrail((t) => [...t, page]);
  // A carry page that had no chats was passed over: Back from the name goes to the page before it.
  const back = () => setTrail((t) => t.slice(0, t.at(-2)?.kind === 'carry' && (t.at(-2) as { skipped?: boolean }).skipped ? -2 : -1));
  const skip = (folder: string) =>
    setTrail((t) => [...t.slice(0, -1), { kind: 'carry', folder, skipped: true }, named(folder, { here: true })]);
  const choose = shell()?.pickFolder;
  const named = (folder: string, how: { here: boolean; carry?: Carry | null }): Page => ({
    kind: 'name',
    draft: { icon: <FolderOpen />, base: nameOf(folder), folder, here: how.here, ...(how.carry ? { carry: how.carry } : {}) },
  });
  // A folder on this Mac offers its Claude Code chats first; one with none to carry goes on to its name.
  const fromFolder = (folder: string, { here = false } = {}) => push(here ? { kind: 'carry', folder } : named(folder, { here: false }));
  const fromUrl = (url: string) => push({ kind: 'name', draft: { icon: <GitBranch />, base: workspaceNameOf(repoName(url)), url } });
  const open = () =>
    choose
      ? void choose().then(
          (r) => r.ok && r.path && fromFolder(r.path, { here: true }),
          () => undefined,
        )
      : push({ kind: 'type' });
  const body = (page: Page) => {
    switch (page.kind) {
      case 'choose':
        return (
          <div className="flex flex-col gap-3">
            <Found pick={(folder) => fromFolder(folder, { here: true })} />
            <Way icon={<FolderOpen size={16} />} word="Open a folder" onClick={open} />
            <Way icon={<GitBranch size={16} />} word="Get from a link" onClick={() => push({ kind: 'clone' })} />
            <Way
              icon={<Plus size={16} />}
              word="Start empty"
              onClick={() => push({ kind: 'name', draft: { icon: <Plus />, base: 'project' } })}
            />
          </div>
        );
      case 'type':
        return <Typed back={back} go={(folder) => fromFolder(folder)} />;
      case 'clone':
        return (
          <NeedsGit>
            <Clone back={back} go={fromUrl} />
          </NeedsGit>
        );
      case 'carry':
        return (
          <CarryStep
            path={page.folder}
            name={nameOf(page.folder)}
            busy={false}
            inWindow
            onBack={back}
            onSkip={() => skip(page.folder)}
            onGo={(carry) => push(named(page.folder, { here: true, carry }))}
          />
        );
      case 'name':
        return <NameStep draft={page.draft} onBack={back} onMade={close} />;
    }
  };
  const titles: Record<Page['kind'], string | undefined> = {
    choose: undefined,
    type: 'Open a folder',
    clone: 'Get from a link',
    carry: 'Carry on from Claude Code',
    name: 'Name it',
  };
  return (
    <StepModal
      title={title}
      size="lg"
      onClose={() => close()}
      step={trail.length - 1}
      steps={trail.map((page) => ({ body: body(page), own: page.kind !== 'choose', title: titles[page.kind] }))}
    />
  );
}

/** A new team, from the sidebar or the town (`title` says it in the words of each); resolves with it and its lead once it is made. */
export function newWorkspace(title = 'New workspace'): Promise<Made | undefined> {
  return openModal<Made>((close) => <Start title={title} close={close} />);
}
