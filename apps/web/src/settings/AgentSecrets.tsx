// An agent's secrets: each by name with when it was set and Replace; a value is pasted in and saved, never shown back.
import { useRead, useWrite, why } from '@handline/app-data';
import { Check, KeyRound } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { Row, Section } from '#src/settings/RegistryRow.tsx';
import { day } from '#src/format/time.ts';
import { Button } from '#src/ui/Button.tsx';
import { Input } from '#src/ui/Field.tsx';
import { toast } from '#src/ui/toast.tsx';

const NAME = /^[A-Za-z_][A-Za-z0-9_]*$/;

const named = (name: ReactNode) => (
  <span className="flex min-w-0 items-center gap-2">
    <KeyRound size={14} className="shrink-0 text-muted" />
    <span className="truncate font-mono">{name}</span>
  </span>
);

export function Secrets({ agent }: { agent: string }) {
  const list = useRead('secrets.list', { agent }).data?.secrets;
  const [replacing, setReplacing] = useState<string>();
  if (!list) return null;
  const own = list.filter((s) => s.scope === 'agent');
  return (
    <Section title="Secrets">
      {own.map((s) =>
        replacing === s.name ? (
          <Row key={s.name} label={named(s.name)}>
            <Paste agent={agent} name={s.name} done={() => setReplacing(undefined)} cancelable />
          </Row>
        ) : (
          <Row key={s.name} label={named(s.name)} end={<Button onClick={() => setReplacing(s.name)}>Replace</Button>}>
            <span className="text-muted">set · {day(s.set_at)}</span>
          </Row>
        ),
      )}
      <NewSecret agent={agent} />
    </Section>
  );
}

/** A value pasted for a named secret, saved by Save or Enter; the box empties once it is kept. */
function Paste({ agent, name, done, cancelable = false }: { agent: string; name: string; done?: () => void; cancelable?: boolean }) {
  const set = useWrite('secret.set');
  const [value, setValue] = useState('');
  const save = () =>
    value &&
    NAME.test(name) &&
    set.mutate(
      { agent, name, value },
      {
        onSuccess: () => {
          setValue('');
          done?.();
        },
        onError: (e) => toast(`Did not save: ${why(e) || 'try again'}`, { tone: 'warning' }),
      },
    );
  return (
    <>
      <div className="w-64">
        <Input
          type="password"
          autoComplete="off"
          aria-label={`${name || 'Secret'} value`}
          placeholder="Paste value"
          value={value}
          onChange={(e) => setValue(e.target.value)}
          onKeyDown={(e) => (e.key === 'Escape' ? done?.() : e.key === 'Enter' && !e.nativeEvent.isComposing && save())}
        />
      </div>
      <Button variant="primary" icon={<Check />} busy={set.isPending} disabled={!value || !NAME.test(name)} onClick={save}>
        Save
      </Button>
      {done && name && cancelable && (
        <Button variant="ghost" onClick={done}>
          Cancel
        </Button>
      )}
    </>
  );
}

/** A new secret: its name typed in the label's place, then its value. */
function NewSecret({ agent }: { agent: string }) {
  const [name, setName] = useState('');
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
      <Paste agent={agent} name={name} done={() => setName('')} />
    </Row>
  );
}
