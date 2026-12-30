/* eslint-disable handline/copy -- the owner-approved Settings design's words */
// An agent's or a workspace's secrets: each by name with when it was set and Edit (a new value, or Hide from agent switched); a value is pasted in or read from a file and saved, never shown back.
import { useRead, useWrite } from '@handline/app-data';
import { Check, EyeOff, Lock, Plus, Trash2 } from 'lucide-react';
import { useKept } from '@handline/app-react';
import { useState, type ReactNode } from 'react';
import { Row, Section } from '#src/settings/RegistryRow.tsx';
import { day } from '@handline/app-core/shared';
import { Button } from '#src/ui/Button.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { control } from '#src/ui/Field.tsx';
import { InfoTip } from '#src/ui/InfoTip.tsx';
import { SecretValue } from '#src/ui/SecretValue.tsx';

const NAME = /^[A-Za-z_][A-Za-z0-9_]*$/;

const named = (name: ReactNode) => (
  <span className="flex items-center gap-2">
    <Lock size={14} className="shrink-0 text-muted" aria-hidden />
    <span className="block truncate font-mono">{name}</span>
  </span>
);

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
    <Section
      title="Secrets"
      icon={<Lock size={16} />}
      about="Values agents get as environment variables. Saved values are never shown again."
    >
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
          <Button onClick={replace}>Replace</Button>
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
  fresh = false,
}: {
  owner: SecretOwner;
  /** Which row's draft this is: the secret it replaces, or new. */
  slot: string;
  name: string;
  done?: () => void;
  cancelable?: boolean;
  runsOnly?: boolean;
  /** Lays out as the New secret form: the Value box titled, the button reading Add secret, in a grid its parent makes. */
  fresh?: boolean;
}) {
  const set = useWrite('secret.set');
  const mode = useWrite('secret.mode');
  const [value, setValue, dropValue] = useKept(`secret:${ownerKey(owner)}:${slot}:value`, '', { secret: true });
  const [file, setFile, dropFile] = useKept<string | undefined>(`secret:${ownerKey(owner)}:${slot}:file`, undefined, { secret: true });
  const [runs, setRuns, dropRuns] = useKept(`secret:${ownerKey(owner)}:${slot}:runs`, runsOnly);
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
  const box = (
    <SecretValue
      name={name}
      input={{ value, file }}
      set={(v) => {
        setValue(v.value);
        setFile(v.file);
      }}
      placeholder={editing ? 'Keep current value' : fresh ? 'Paste the value' : 'Paste value'}
      onKeyDown={(e) => (e.key === 'Escape' ? leave() : e.key === 'Enter' && !e.nativeEvent.isComposing && save())}
      className="flex-1 basis-full @[520px]:basis-auto"
    />
  );
  const hide = (
    <label className="flex shrink-0 items-center gap-1.5 text-sm">
      <input type="checkbox" checked={runs} onChange={(e) => setRuns(e.target.checked)} />
      Hide from agent
    </label>
  );
  const button = (
    <Button
      variant="primary"
      icon={fresh ? <Plus /> : <Check />}
      busy={set.isPending || mode.isPending}
      disabled={!(value || moved) || !NAME.test(name)}
      onClick={save}
    >
      {fresh ? 'Add secret' : 'Save'}
    </Button>
  );
  if (fresh)
    return (
      <>
        <div className="flex flex-col gap-1 @[520px]:col-span-2">
          <span className="text-sm text-fg">Value</span>
          {box}
        </div>
        <div className="flex flex-wrap items-center gap-3 @[520px]:col-span-3">
          <span className="flex min-w-0 flex-1 items-center gap-1.5">
            {hide}
            <InfoTip label="About Hide from agent">Only the commands it runs get the value, never its chat.</InfoTip>
          </span>
          {button}
        </div>
      </>
    );
  return (
    <>
      {box}
      {hide}
      <span className="ml-auto flex shrink-0 items-center gap-2">
        {done && name && cancelable && (
          <Button variant="ghost" onClick={leave}>
            Cancel
          </Button>
        )}
        {button}
      </span>
    </>
  );
}

/** A new secret: a titled Name and a titled Value side by side, then Hide from agent and Add secret; stacked when narrow. */
function NewSecret({ owner }: { owner: SecretOwner }) {
  const [name, setName, dropName] = useKept(`secret:${ownerKey(owner)}:new:name`, '');
  return (
    <div className="flex flex-col gap-3 px-4 py-4 text-sm">
      <span className="font-medium text-fg">New secret</span>
      <div className="grid gap-3 @[520px]:grid-cols-3">
        <label className="flex flex-col gap-1">
          <span className="text-sm text-fg">Name</span>
          <input
            aria-label="Secret name"
            placeholder="e.g. GITHUB_TOKEN"
            value={name}
            onChange={(e) => setName(e.target.value.toUpperCase().replace(/[^A-Z0-9_]/g, ''))}
            className={`${control} font-mono`}
          />
        </label>
        <Paste owner={owner} slot="new" name={name} done={dropName} fresh />
      </div>
    </div>
  );
}
