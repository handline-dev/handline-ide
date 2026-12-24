import { baseName } from '#src/format/path.ts';
import { useKept } from '@handline/app-react';
import { useRead, useRepos } from '@handline/app-data';
import { ArrowRight, FolderGit2, FolderOpen, GitBranch, Plus } from 'lucide-react';
import { useMasterWord } from '#src/connection/PlaceWord.tsx';
import { useState, type ReactNode, type SubmitEvent } from 'react';
import { Button } from '#src/ui/Button.tsx';
import { Field, Input } from '#src/ui/Field.tsx';
import { ModalFrame, openModal, type Close } from '#src/ui/modal.tsx';
import { shell } from '#src/shell.ts';
import { workspaceNameOf } from '#src/onboarding/firstTask.ts';
import { NeedsGit } from '#src/install/install.tsx';
import { CarryStep, type Carry } from '#src/onboarding/CarryStep.tsx';
import { NameStep, type Draft, type Made } from '#src/workspace/NameStep.tsx';

/** A folder's workspace name, from its last part, as onboarding names it. */
export const nameOf = (folder: string) => workspaceNameOf(baseName(folder));

/** Where no folder picker is (a browser): the folder typed. */
function Typed({ go }: { go: (folder: string) => void }) {
  const [folder, setFolder] = useKept('new-workspace:folder', '');
  const ready = !!folder.trim();
  const submitFolder = (e: SubmitEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (ready) go(folder.trim());
  };
  return (
    <form className="flex flex-col gap-3" onSubmit={submitFolder}>
      <Field label="Folder">
        <Input autoFocus value={folder} onChange={(e) => setFolder(e.target.value)} placeholder="/path/to/folder" />
      </Field>
      <div className="flex justify-end gap-2 pt-1">
        <Button type="submit" variant="primary" icon={<ArrowRight />} disabled={!ready}>
          Next
        </Button>
      </div>
    </form>
  );
}

/** Clone: the repository's address; it is cloned on the machine the name step picks, and the team is made on it. */
function Clone({ go }: { go: (url: string) => void }) {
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
    <form className="flex flex-col gap-3" onSubmit={submitClone}>
      <Field label="Link" error={url.trim() && !looksRight ? "That isn't a repository link" : undefined}>
        <Input autoFocus value={url} onChange={(e) => setUrl(e.target.value)} placeholder="https://github.com/you/project.git" />
      </Field>
      <div className="flex justify-end gap-2 pt-1">
        <Button type="submit" variant="primary" icon={<ArrowRight />} disabled={!ready}>
          Next
        </Button>
      </div>
    </form>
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

type Step = 'choose' | 'type' | 'clone';

/** A new team: a folder, a repository or an empty start, then its name is asked, offered from that. */
function Start({ close }: { close: Close<Made> }) {
  const [step, setStep] = useState<Step>('choose');
  const [draft, name] = useState<Draft | null>(null);
  const choose = shell()?.pickFolder;
  // A folder on this Mac offers its Claude Code chats first; one with none to carry goes on to its name.
  const [carrying, setCarrying] = useState<string | null>(null);
  const [noChats, setNoChats] = useState(false);
  const named = (folder: string, how: { here: boolean; carry?: Carry | null }) =>
    name({ icon: <FolderOpen />, base: nameOf(folder), folder, here: how.here, ...(how.carry ? { carry: how.carry } : {}) });
  const fromFolder = (folder: string, { here = false } = {}) => (here ? setCarrying(folder) : named(folder, { here: false }));
  const fromUrl = (url: string) => name({ icon: <GitBranch />, base: workspaceNameOf(repoName(url)), url });
  const skipChats = () => {
    setNoChats(true);
    if (carrying) named(carrying, { here: true });
  };
  // No chats were offered: back is the choice before them.
  const backFromName = () => {
    name(null);
    if (noChats) setCarrying(null);
    setNoChats(false);
  };
  if (carrying && !draft)
    return (
      <CarryStep
        path={carrying}
        name={nameOf(carrying)}
        busy={false}
        inWindow
        onBack={() => setCarrying(null)}
        onSkip={skipChats}
        onGo={(carry) => named(carrying, { here: true, carry })}
      />
    );
  if (draft) return <NameStep draft={draft} onBack={backFromName} onMade={close} />;
  if (step === 'type') return <Typed go={(folder) => fromFolder(folder)} />;
  if (step === 'clone')
    return (
      <NeedsGit>
        <Clone go={fromUrl} />
      </NeedsGit>
    );
  const open = () =>
    choose
      ? void choose().then(
          (r) => r.ok && r.path && fromFolder(r.path, { here: true }),
          () => undefined,
        )
      : setStep('type');
  return (
    <div className="flex flex-col gap-3">
      <Found pick={(folder) => fromFolder(folder, { here: true })} />
      <Way icon={<FolderOpen size={16} />} word="Open a folder" onClick={open} />
      <Way icon={<GitBranch size={16} />} word="Get from a link" onClick={() => setStep('clone')} />
      <Way icon={<Plus size={16} />} word="Start empty" onClick={() => name({ icon: <Plus />, base: 'project' })} />
    </div>
  );
}

/** A new team, from the sidebar or the town (`title` says it in the words of each); resolves with it and its lead once it is made. */
export function newWorkspace(title = 'New workspace'): Promise<Made | undefined> {
  return openModal<Made>((close) => (
    <ModalFrame title={title} onClose={() => close()}>
      <Start close={close} />
    </ModalFrame>
  ));
}
