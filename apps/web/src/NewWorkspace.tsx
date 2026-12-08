import { baseName } from '#src/format/path.ts';
import { useWrite } from '@handline/app-data';
import { ArrowRight, FolderOpen, GitBranch, Plus } from 'lucide-react';
import { useState, type ReactNode, type SubmitEvent } from 'react';
import { Button } from '#src/ui/Button.tsx';
import { Field, Input } from '#src/ui/Field.tsx';
import { ModalFrame, openModal, type Close } from '#src/ui/modal.tsx';
import { shell } from '#src/shell.ts';
import { workspaceNameOf } from '#src/onboarding/firstTask.ts';
import { NeedsGit } from '#src/install/install.tsx';
import { createParams } from '#src/newTeam.ts';
import { NameStep, type Draft, type Made } from '#src/workspace/NameStep.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';

/** A folder's workspace name, from its last part, as onboarding names it. */
export const nameOf = (folder: string) => workspaceNameOf(baseName(folder));

/** Where no folder picker is (a browser): the folder typed. */
function Typed({ go, close }: { go: (folder: string) => void; close: Close<string> }) {
  const [folder, setFolder] = useState('');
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
        <Button onClick={() => close()}>Cancel</Button>
        <Button type="submit" variant="primary" icon={<ArrowRight />} disabled={!ready}>
          Next
        </Button>
      </div>
    </form>
  );
}

/** Clone: the repository's address; it is cloned on the machine the name step picks, and the team is made on it. */
function Clone({ go, close }: { go: (url: string) => void; close: Close<string> }) {
  const [url, setUrl] = useState('');
  const ready = !!url.trim();
  const submitClone = (e: SubmitEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (ready) go(url.trim());
  };
  return (
    <form className="flex flex-col gap-3" onSubmit={submitClone}>
      <Field label="Repository address">
        <Input autoFocus value={url} onChange={(e) => setUrl(e.target.value)} placeholder="https://github.com/you/project.git" />
      </Field>
      <div className="flex justify-end gap-2 pt-1">
        <Button onClick={() => close()}>Cancel</Button>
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

/** Makes a team named `name` (checked already): on `folder`, else in a new folder the daemon makes; `made` is its
 *  name and the operation making it, once begun. */
export function useMakeTeam() {
  const create = useWrite('workspace.create');
  const [made, setMade] = useState<{ name: string; operation: string } | null>(null);
  const make = (name: string, how: { folder?: string } = {}) => {
    if (create.isPending) return;
    create.mutate(createParams(name, how), {
      onSuccess: (r) => setMade({ name, operation: (r as { operation: string }).operation }),
      onError: (e) => toastFailed('Not created', e),
    });
  };
  return { ready: !create.isPending, make, made };
}

type Step = 'choose' | 'type' | 'clone';

/** A new team: a folder, a repository or an empty start, then its name is asked, offered from that. */
function Start({ close }: { close: Close<Made> }) {
  const [step, setStep] = useState<Step>('choose');
  const [draft, name] = useState<Draft | null>(null);
  const choose = shell()?.pickFolder;
  const fromFolder = (folder: string, { here = false } = {}) => name({ icon: <FolderOpen />, base: nameOf(folder), folder, here });
  const fromUrl = (url: string) => name({ icon: <GitBranch />, base: workspaceNameOf(repoName(url)), url });
  if (draft) return <NameStep draft={draft} onBack={() => name(null)} onMade={close} />;
  if (step === 'type') return <Typed go={(folder) => fromFolder(folder)} close={() => close()} />;
  if (step === 'clone')
    return (
      <NeedsGit>
        <Clone go={fromUrl} close={() => close()} />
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
      <Way icon={<FolderOpen size={16} />} word="Open a folder" onClick={open} />
      <Way icon={<GitBranch size={16} />} word="Clone a repository" onClick={() => setStep('clone')} />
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
