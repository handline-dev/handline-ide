// The second step of Add workspace: its name, offered from the tile, the folder or the repository, and where it works; Create makes it.
import { useDirectory, useRead, useWrite, why } from '@handline/app-data';
import { ArrowLeft, FolderOpen, Plus } from 'lucide-react';
import { IconButton } from '#src/ui/IconButton.tsx';
import { useEffect, useRef, useState, type ReactNode, type SubmitEvent } from 'react';
import { asName, checkName, createParams, freeName, takenNames } from '#src/newTeam.ts';
import { toast } from '#src/ui/toast.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Field, Input } from '#src/ui/Field.tsx';
import { useSelectWhen } from '#src/ui/guard.ts';
import { tilde } from '#src/format/path.ts';
import { useProjectsFolder } from '#src/workspace/projectsFolder.ts';

/** A team about to be made: its tile's icon and word, the name offered, and its folder or its lead's role. */
export type Draft = { icon: ReactNode; word?: string; base: string; folder?: string; role?: string };

/** What Add workspace resolves with: the new workspace's name and its lead's key, whose chat opens. */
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
    if (op?.state === 'failed') toast(op.message ?? `${name}'s lead did not start.`, { tone: 'warning' });
    onMade({ name, lead });
  });
  return {
    step: operation && op?.state !== 'failed' ? (op?.step ?? 'Starting…') : null,
    failed: operation && op?.state === 'failed' && !listed ? (op.message ?? 'The workspace was not made.') : null,
  };
}

export function NameStep({ draft, onBack, onMade }: { draft: Draft; onBack: () => void; onMade: (m: Made) => void }) {
  const taken = useTakenNames();
  const [typed, setTyped] = useState(() => freeName(draft.base, taken));
  const [operation, setOperation] = useState<string | null>(null);
  const create = useWrite('workspace.create');
  // Once it is being made its own name is taken: the check stops at the name it was made with.
  const check = checkName(typed, create.isPending || operation ? [] : taken);
  const creating = useCreating(operation, check.name, onMade);
  const busy = create.isPending || !!creating.step;
  const box = useSelectWhen<HTMLInputElement>(true);
  const parent = useProjectsFolder();
  const submit = (e: SubmitEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (busy || check.error) return;
    setOperation(null); // a failed create's words go; this one's answer shows
    create.mutate(createParams(check.name, draft), { onSuccess: (r) => setOperation((r as { operation: string }).operation) });
  };
  // A new name drops the refusal of the one before.
  const type = (text: string) => {
    create.reset();
    setTyped(asName(text));
  };
  const said = typed.trim() && check.name !== typed.trim() && !check.error ? `Saved as ${check.name}` : undefined;
  const error = creating.failed ?? (create.error ? why(create.error) : typed ? check.error : undefined);
  return (
    <form className="flex flex-col gap-4" onSubmit={submit}>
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
          {draft.word && `${draft.word} · `}
          {draft.folder ?? (parent.folder && `${tilde(parent.folder)}/${check.name || '…'}`)}
        </span>
        {!draft.folder && (
          <IconButton label="Change folder" disabled={busy || !parent.folder} onClick={() => void parent.change()}>
            <FolderOpen size={14} />
          </IconButton>
        )}
      </div>
      <div className="flex items-center gap-2">
        <Button icon={<ArrowLeft />} disabled={busy} onClick={onBack}>
          Back
        </Button>
        <span className="flex-1 truncate text-right text-xs text-muted">{creating.step}</span>
        <Button type="submit" variant="primary" icon={<Plus />} busy={busy} disabled={!!check.error}>
          Create
        </Button>
      </div>
    </form>
  );
}
