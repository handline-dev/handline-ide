// An agent's or a workspace's secrets: each by name with when it was set and Edit (a new value, or Hide from agent switched); a value is pasted in or read from a file and saved, never shown back.
import { useRead, useWrite } from '@handline/app-data';
import { Check, EyeOff, File as FileIcon, Trash2 } from 'lucide-react';
import { useKept } from '@handline/app-react';
import { useRef, useState, type ReactNode } from 'react';
import { Row, Section } from '#src/settings/RegistryRow.tsx';
import { day } from '@handline/app-core/shared';
import { Button } from '#src/ui/Button.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { Input, control } from '#src/ui/Field.tsx';

const NAME = /^[A-Za-z_][A-Za-z0-9_]*$/;
const fileBox = `${control} pr-8`;

const named = (name: ReactNode) => <span className="block truncate font-mono">{name}</span>;

const keyOf = (s: { name: string; runs_only: boolean }) => `${s.runs_only ? 'run.' : ''}${s.name}`;

/** Whose secrets: an agent's own, a workspace's (by its key), or with neither the cluster's; every write is sent with it. */
export type SecretOwner = { agent: string } | { workspace: string } | Record<string, never>;
const scopeOf = (owner: SecretOwner) => ('agent' in owner ? 'agent' : 'workspace' in owner ? 'workspace' : 'cluster');
/** The owner as one key, which a kept draft is filed under. */
const ownerKey = (owner: SecretOwner) => ('agent' in owner ? owner.agent : 'workspace' in owner ? `ws:${owner.workspace}` : 'cluster');

export function Secrets({ owner }: { owner: SecretOwner }) {
  const list = useRead('secrets.list', owner).data?.secrets;
  const [replacing, setReplacing] = useState<string>();
  if (!list) return null;
  const own = list.filter((s) => s.scope === scopeOf(owner));
  return (
    <Section title="Secrets">
      <div className="@container">
        {own.map((s) =>
          replacing === keyOf(s) ? (
            <Row key={keyOf(s)} label={named(s.name)}>
              <Paste owner={owner} slot={keyOf(s)} name={s.name} runsOnly={s.runs_only} done={() => setReplacing(undefined)} cancelable />
            </Row>
          ) : (
            <Saved key={keyOf(s)} owner={owner} secret={s} replace={() => setReplacing(keyOf(s))} />
          ),
        )}
        <NewSecret owner={owner} />
      </div>
    </Section>
  );
}

type Secret = { name: string; runs_only: boolean; set_at: string };

/** A kept secret: when it was set, Edit, and a trash that asks in the row before it removes. */
function Saved({ owner, secret: s, replace }: { owner: SecretOwner; secret: Secret; replace: () => void }) {
  const remove = useWrite('secret.remove');
  const [asking, setAsking] = useState(false);
  if (asking)
    return (
      <Row
        label={named(s.name)}
        end={
          <span className="flex items-center gap-2">
            <Button onClick={() => setAsking(false)}>Cancel</Button>
            <Button
              variant="danger"
              icon={<Trash2 />}
              busy={remove.isPending}
              onClick={() =>
                remove.mutate({ ...owner, name: s.name, runs_only: s.runs_only }, { onError: (e) => toastFailed("Couldn't remove", e) })
              }
            >
              Remove
            </Button>
          </span>
        }
      >
        <span className="text-muted">Remove this secret?</span>
      </Row>
    );
  return (
    <Row
      label={named(s.name)}
      end={
        <span className="flex items-center gap-1">
          <Button onClick={replace}>Edit</Button>
          <IconButton label={`Remove ${s.name}`} className="size-7 rounded-md" onClick={() => setAsking(true)}>
            <Trash2 size={14} />
          </IconButton>
        </span>
      }
    >
      <span className="flex min-w-0 items-center gap-1.5 overflow-hidden text-muted">
        <span className="truncate">Set {day(s.set_at)}</span>
        {s.runs_only && (
          <>
            <span aria-hidden>·</span>
            <EyeOff size={13} aria-label="Hidden from agent" className="shrink-0" />
            <span className="hidden truncate @[520px]:inline">Hidden from agent</span>
          </>
        )}
      </span>
    </Row>
  );
}

/** A value pasted, or a file's contents (a .p8 is several lines, which a password box drops), saved by Save or Enter; the box
 * empties once it is kept. Hide from agent starts as the secret's own when it is replaced. */
function Paste({
  slot,
  owner,
  name,
  done,
  cancelable = false,
  runsOnly = false,
}: {
  owner: SecretOwner;
  /** Which row's draft this is: the secret it replaces, or new. */
  slot: string;
  name: string;
  done?: () => void;
  cancelable?: boolean;
  runsOnly?: boolean;
}) {
  const set = useWrite('secret.set');
  const mode = useWrite('secret.mode');
  const [value, setValue, dropValue] = useKept(`secret:${ownerKey(owner)}:${slot}:value`, '', { secret: true });
  const [file, setFile, dropFile] = useKept<string | undefined>(`secret:${ownerKey(owner)}:${slot}:file`, undefined, { secret: true });
  const [runs, setRuns, dropRuns] = useKept(`secret:${ownerKey(owner)}:${slot}:runs`, runsOnly);
  const picker = useRef<HTMLInputElement>(null);
  const clear = () => {
    dropValue();
    dropFile();
  };
  const leave = () => {
    clear();
    dropRuns();
    done?.();
  };
  // Editing a kept secret: an empty value keeps it, and only the checkbox moving switches its mode, with no retype.
  const editing = cancelable && !!name;
  const moved = editing && runs !== runsOnly;
  const save = () => {
    if (!NAME.test(name)) return;
    if (value) return set.mutate({ ...owner, name, value, runs_only: runs }, { onSuccess: leave });
    // A refusal is reported, and the list put back, by the write layer itself.
    if (moved) mode.mutate({ ...owner, name, runs_only: runs }, { onSuccess: leave });
  };
  const pick = async (input: HTMLInputElement) => {
    const f = input.files?.[0];
    input.value = '';
    if (!f) return;
    setValue(await f.text());
    setFile(f.name);
  };
  return (
    <>
      <div className="relative min-w-0 flex-1 basis-full @[520px]:basis-auto">
        {file ? (
          <span className={`${fileBox} flex items-center`}>
            <span className="truncate">{file}</span>
          </span>
        ) : (
          <Input
            type="password"
            autoComplete="off"
            aria-label={`${name || 'Secret'} value`}
            placeholder={editing ? 'Keep current value' : 'Paste value'}
            value={value}
            className="pr-8"
            onChange={(e) => setValue(e.target.value)}
            onKeyDown={(e) => (e.key === 'Escape' ? leave() : e.key === 'Enter' && !e.nativeEvent.isComposing && save())}
          />
        )}
        <button
          type="button"
          aria-label="From a file"
          title="From a file"
          onClick={() => (file ? clear() : picker.current?.click())}
          className="absolute top-1/2 right-1.5 flex size-6 -translate-y-1/2 items-center justify-center rounded text-muted hover:text-fg"
        >
          <FileIcon size={14} />
        </button>
        <input ref={picker} type="file" hidden onChange={(e) => void pick(e.target)} />
      </div>
      <label className="flex shrink-0 items-center gap-1.5 text-sm">
        <input type="checkbox" checked={runs} onChange={(e) => setRuns(e.target.checked)} />
        Hide from agent
      </label>
      <span className="ml-auto flex shrink-0 items-center gap-2">
        {done && name && cancelable && (
          <Button variant="ghost" onClick={leave}>
            Cancel
          </Button>
        )}
        <Button
          variant="primary"
          icon={<Check />}
          busy={set.isPending || mode.isPending}
          disabled={!(value || moved) || !NAME.test(name)}
          onClick={save}
        >
          Save
        </Button>
      </span>
    </>
  );
}

/** A new secret: its name typed in the label's place, then its value; narrower than 520px the name, the value and the rest stack. */
function NewSecret({ owner }: { owner: SecretOwner }) {
  const [name, setName, dropName] = useKept(`secret:${ownerKey(owner)}:new:name`, '');
  return (
    <div className="flex min-h-11 flex-wrap items-center gap-2 border-b border-border py-1.5 text-sm @[520px]:flex-nowrap @[520px]:gap-4">
      <input
        aria-label="Secret name"
        placeholder="Add secret"
        value={name}
        onChange={(e) => setName(e.target.value.toUpperCase().replace(/[^A-Z0-9_]/g, ''))}
        className={`${control} basis-full font-mono @[520px]:w-52 @[520px]:shrink-0 @[520px]:basis-auto @[520px]:border-transparent @[520px]:bg-transparent @[520px]:px-0`}
      />
      <Paste owner={owner} slot="new" name={name} done={dropName} />
    </div>
  );
}
