// The second step of New workspace: its name, offered from the tile, the folder or the repository, and where it works; Create makes it.
import { useKept } from '@handline/app-react';
import { useDirectory, useRead, useWrite } from '@handline/app-data';
import { FolderOpen, Plus } from 'lucide-react';
import { IconButton } from '#src/ui/IconButton.tsx';
import { useEffect, useRef, useState, type ReactNode, type SubmitEvent } from 'react';
import { asName, checkName, createParams, freeName, takenNames } from '#src/newTeam.ts';
import { toast } from '#src/ui/toast.tsx';
import { Button } from '#src/ui/Button.tsx';
import { StepPart } from '#src/ui/StepModal.tsx';
import { failureOf } from '#src/ui/toastFailed.ts';
import { Field, Input } from '#src/ui/Field.tsx';
import { useSelectWhen } from '#src/ui/guard.ts';
import { tilde } from '#src/format/path.ts';
import { useProjectsFolder } from '#src/workspace/projectsFolder.ts';
import { MachinePick, useMachines } from '#src/workspace/MachinePick.tsx';
import { prompt } from '#src/ui/modal.tsx';
import type { Carry } from '#src/onboarding/CarryStep.tsx';

/** A team about to be made: its icon, the name offered, and its folder (`here`: opened on this Mac) or the repository to clone. */
export type Draft = { icon: ReactNode; base: string; folder?: string; here?: boolean; url?: string; carry?: Carry };

/** What New workspace resolves with: the new workspace's name and its lead's key, whose chat opens. */
export type Made = { name: string; lead: string };

/** The names a workspace may not take, but `own`'s (the workspace being renamed): every other workspace's, any agent's, a handle. */
export function useTakenNames(own?: string): string[] {
  const workspaces = useRead('workspaces.list', {}).data?.workspaces ?? [];
  const agents = useRead('agents.list', {}).data?.agents ?? [];
  const people = useRead('people.list', {}).data?.people ?? [];
  return takenNames(
    workspaces.filter((w) => w.key !== own),
    agents,
    people,
  );
}

/** A create that failed after the workspace was registered: its lead did not start, and its chat offers the fix (the Connect bar). */
const isRegistered = (op?: { result?: unknown } | null) => (op?.result as { registered?: boolean } | null)?.registered === true;

/** Watches the create; closes with the workspace once its lead is in the agent list, so its chat can open. A lead that did not start
 *  leaves the workspace made: it opens all the same and a toast says why; a create that made nothing says why under the name. */
function useCreating(operation: string | null, name: string, onMade: (m: Made) => void) {
  const op = useRead('operation.get', { operation: operation ?? '' }, { enabled: !!operation }).data;
  const lead = useRead('workspaces.list', {}).data?.workspaces.find((w) => w.name === name)?.lead;
  const listed = useDirectory().agents.some((a) => a.key === lead);
  const ended = !!operation && (op?.state === 'done' || op?.state === 'failed');
  const fired = useRef(false);
  useEffect(() => {
    if (!ended || !listed || !lead || fired.current) return;
    fired.current = true;
    if (op?.state === 'failed' && !isRegistered(op)) toast(op.message ?? `${name}'s coordinator did not start`, { tone: 'warning' });
    onMade({ name, lead });
  });
  return {
    step: operation && op?.state !== 'failed' ? (op?.step ?? 'Starting…') : null,
    failed: operation && op?.state === 'failed' && !listed && !isRegistered(op) ? (op.message ?? 'Workspace not made') : null,
  };
}

export function NameStep({ draft, onBack, onMade }: { draft: Draft; onBack: () => void; onMade: (m: Made) => void }) {
  const taken = useTakenNames();
  const [typed, setTyped] = useKept('new-workspace:name', freeName(draft.base, taken));
  const [operation, setOperation] = useState<string | null>(null);
  const create = useWrite('workspace.create', undefined, { inline: true }); // this step says a refusal itself, in a card
  const clone = useWrite('folder.clone', undefined, { inline: true });
  const [picked, pick] = useState<string | null>(null);
  // A folder typed, and a clone made, are the machine's they were for: another pick drops them.
  const [typedOn, setTypedOn] = useState<{ node: string; path: string } | null>(null);
  const [cloned, setCloned] = useState<{ node: string; path: string } | null>(null);
  const machines = useMachines(picked);
  const atNode = machines.at?.node?.id ?? '';
  const typedFolder = typedOn?.node === atNode ? typedOn.path : null;
  const away = !draft.here && !!machines.at && machines.at.node?.id !== machines.here;
  // Once it is being made its own name is taken: the check stops at the name it was made with.
  const check = checkName(typed, create.isPending || operation ? [] : taken);
  const creating = useCreating(operation, check.name, onMade);
  const busy = create.isPending || clone.isPending || !!creating.step;
  const box = useSelectWhen<HTMLInputElement>(true);
  const parent = useProjectsFolder();
  const submit = () => {
    if (busy || check.error) return;
    setOperation(null); // a failed create's words go; this one's answer shows
    const machine = draft.here ? (machines.here ?? undefined) : machines.at?.node?.id;
    const made = (folder?: string) =>
      create.mutate(createParams(check.name, { ...draft, folder, machine }), {
        onSuccess: (r) => setOperation((r as { operation: string }).operation),
      });
    create.reset();
    clone.reset();
    const done = cloned?.node === atNode ? cloned.path : null; // a create that failed after its clone takes that clone again
    // A promise, not mutate's callbacks: the copy may outlast the window.
    if (draft.url && !done)
      void clone.mutateAsync({ url: draft.url, ...(machine ? { machine } : {}) }).then(
        (r) => {
          const path = (r as { path: string }).path;
          setCloned({ node: atNode, path });
          made(path);
        },
        () => {},
      );
    else made(done ?? draft.folder ?? typedFolder ?? undefined);
  };
  const submitForm = (e: SubmitEvent<HTMLFormElement>) => {
    e.preventDefault();
    submit();
  };
  // Another machine's folder is typed: the folder picker browses only this Mac.
  const changeFolder = async () => {
    if (!away) return void parent.change();
    const path = (await prompt({ title: `Folder on ${machines.at?.name ?? ''}`, initial: typedFolder ?? '', submitText: 'Use' }))?.trim();
    if (path) setTypedOn({ node: atNode, path });
  };
  // A new name drops the refusal of the one before.
  const type = (text: string) => {
    create.reset();
    clone.reset();
    setTyped(asName(text));
  };
  const said = typed.trim() && check.name !== typed.trim() && !check.error ? `Saved as ${check.name}` : undefined;
  const error = typed ? check.error : undefined;
  const failure = creating.failed
    ? { line: creating.failed }
    : create.error
      ? failureOf(create.error)
      : clone.error
        ? failureOf(clone.error)
        : null;
  return (
    <StepPart
      error={failure}
      footer={
        <>
          <Button disabled={busy} onClick={onBack}>
            Back
          </Button>
          <span className="flex-1 truncate text-right text-xs text-muted">{creating.step}</span>
          <Button variant="primary" icon={<Plus />} busy={busy} disabled={!!check.error} onClick={submit}>
            Create
          </Button>
        </>
      }
    >
      <form className="flex flex-col gap-4" onSubmit={submitForm}>
        <Field label="Name" hint={said} error={error}>
          <Input
            autoFocus
            ref={box}
            value={typed}
            disabled={busy}
            onChange={(e) => type(e.target.value)}
            aria-invalid={!!error || undefined}
          />
        </Field>
        <div className="flex min-w-0 items-center gap-2 text-xs text-muted [&>svg]:size-4 [&>svg]:shrink-0">
          {draft.icon}
          <span className="min-w-0 truncate" title={draft.folder}>
            {draft.folder ??
              draft.url ??
              typedFolder ??
              (away ? `~/Handline/${check.name || '…'}` : parent.folder && `${tilde(parent.folder)}/${check.name || '…'}`)}
          </span>
          {!draft.folder && !draft.url && (
            <IconButton label="Change folder" disabled={busy || (!away && !parent.folder)} onClick={() => void changeFolder()}>
              <FolderOpen size={14} />
            </IconButton>
          )}
          <span className="flex-1" />
          {draft.here ? (
            machines.rows.length > 1 && <span className="shrink-0">This Mac</span>
          ) : (
            <MachinePick machines={machines} disabled={busy} pick={pick} />
          )}
        </div>
      </form>
    </StepPart>
  );
}
