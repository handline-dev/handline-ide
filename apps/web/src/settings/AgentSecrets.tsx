// An agent's secrets: each by name with when it was set and Replace; a value is pasted in or read from a file and saved, never shown back.
import { useRead, useWrite } from '@handline/app-data';
import { Check, File as FileIcon } from 'lucide-react';
import { useKept } from '@handline/app-react';
import { useRef, useState, type ReactNode } from 'react';
import { Row, Section } from '#src/settings/RegistryRow.tsx';
import { day } from '@handline/app-core/shared';
import { Button } from '#src/ui/Button.tsx';
import { Input, control } from '#src/ui/Field.tsx';

const NAME = /^[A-Za-z_][A-Za-z0-9_]*$/;
const fileBox = `${control} pr-8`;

const named = (name: ReactNode) => <span className="block truncate font-mono">{name}</span>;

const keyOf = (s: { name: string; runs_only: boolean }) => `${s.runs_only ? 'run.' : ''}${s.name}`;

export function Secrets({ agent }: { agent: string }) {
  const list = useRead('secrets.list', { agent }).data?.secrets;
  const [replacing, setReplacing] = useState<string>();
  if (!list) return null;
  const own = list.filter((s) => s.scope === 'agent');
  return (
    <Section title="Secrets">
      {own.map((s) =>
        replacing === keyOf(s) ? (
          <Row key={keyOf(s)} label={named(s.name)}>
            <Paste agent={agent} slot={keyOf(s)} name={s.name} runsOnly={s.runs_only} done={() => setReplacing(undefined)} cancelable />
          </Row>
        ) : (
          <Row key={keyOf(s)} label={named(s.name)} end={<Button onClick={() => setReplacing(keyOf(s))}>Replace</Button>}>
            <span className="text-muted">
              Set {day(s.set_at)}
              {s.runs_only && ' · Runs only'}
            </span>
          </Row>
        ),
      )}
      <NewSecret agent={agent} />
    </Section>
  );
}

/** A value pasted, or a file's contents (a .p8 is several lines, which a password box drops), saved by Save or Enter; the box
 * empties once it is kept. Runs only starts as the secret's own when it is replaced. */
function Paste({
  agent,
  slot,
  name,
  done,
  cancelable = false,
  runsOnly = false,
}: {
  agent: string;
  /** Which row's draft this is: the secret it replaces, or new. */
  slot: string;
  name: string;
  done?: () => void;
  cancelable?: boolean;
  runsOnly?: boolean;
}) {
  const set = useWrite('secret.set');
  const [value, setValue, dropValue] = useKept(`secret:${agent}:${slot}:value`, '', { secret: true });
  const [file, setFile, dropFile] = useKept<string | undefined>(`secret:${agent}:${slot}:file`, undefined, { secret: true });
  const [runs, setRuns, dropRuns] = useKept(`secret:${agent}:${slot}:runs`, runsOnly);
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
  const save = () =>
    value &&
    NAME.test(name) &&
    set.mutate(
      { agent, name, value, runs_only: runs },
      {
        onSuccess: leave,
      },
    );
  const pick = async (input: HTMLInputElement) => {
    const f = input.files?.[0];
    input.value = '';
    if (!f) return;
    setValue(await f.text());
    setFile(f.name);
  };
  return (
    <>
      <div className="relative w-64">
        {file ? (
          <span className={`${fileBox} flex items-center`}>
            <span className="truncate">{file}</span>
          </span>
        ) : (
          <Input
            type="password"
            autoComplete="off"
            aria-label={`${name || 'Secret'} value`}
            placeholder="Paste value"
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
        Runs only
      </label>
      <span className="ml-auto flex shrink-0 items-center gap-2">
        {done && name && cancelable && (
          <Button variant="ghost" onClick={leave}>
            Cancel
          </Button>
        )}
        <Button variant="primary" icon={<Check />} busy={set.isPending} disabled={!value || !NAME.test(name)} onClick={save}>
          Save
        </Button>
      </span>
    </>
  );
}

/** A new secret: its name typed in the label's place, then its value. */
function NewSecret({ agent }: { agent: string }) {
  const [name, setName, dropName] = useKept(`secret:${agent}:new:name`, '');
  return (
    <Row
      label={named(
        <input
          aria-label="Secret name"
          placeholder="Add secret"
          value={name}
          onChange={(e) => setName(e.target.value.toUpperCase().replace(/[^A-Z0-9_]/g, ''))}
          className="w-full bg-transparent font-mono text-fg outline-none placeholder:text-muted"
        />,
      )}
    >
      <Paste agent={agent} slot="new" name={name} done={dropName} />
    </Row>
  );
}
