// One setting of the registry (settings.list) as a flat row: its name, its control by kind, and at the right either how many agents
// differ (opening their list) or a lock when agents cannot loosen it on their own.
import { useNameOf, useWrite, why, type ReadResult } from '@handline/app-data';
import { Check, ChevronDown, ChevronRight, Lock, Minus, RotateCcw } from 'lucide-react';
import { useEffect, useState, type ReactNode } from 'react';
import { Input, Select } from '#src/ui/Field.tsx';
import { toast } from '#src/ui/toast.tsx';
import { Mark } from '#src/ui/Face.tsx';

export type SettingItem = NonNullable<ReadResult<'settings.list'>['data']>['settings'][number];

const LABEL = 'w-52 shrink-0 text-sm text-fg';

/** A row's frame: label, middle, end; `id` lets Cmd-K scroll to it. */
export function Row({
  id,
  label,
  children,
  end,
  lit,
}: {
  id?: string;
  label: ReactNode;
  children: ReactNode;
  end?: ReactNode;
  lit?: boolean;
}) {
  return (
    <div
      id={id}
      className={`flex min-h-11 items-center gap-4 border-b border-border py-1.5 transition-colors duration-700 ${lit ? 'bg-selected' : ''}`}
    >
      <span className={LABEL}>{label}</span>
      <div className="flex min-w-0 flex-1 items-center gap-2 text-sm">{children}</div>
      {end && <div className="flex shrink-0 items-center text-sm">{end}</div>}
    </div>
  );
}

/** A titled group of rows. */
export function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="flex flex-col">
      <h2 className="pb-1 text-xs font-medium text-muted">{title}</h2>
      {children}
    </section>
  );
}

export const rowId = (key: string) => `setting-${key}`;

/** `choices`: values a text setting takes from a list the daemon keeps elsewhere (models). `lit`: Cmd-K opened Settings at it.
 *  `agent`: the row is that agent's own value, with Reset while it differs from the default. */
export function RegistryRow({
  s,
  choices,
  lit,
  after,
  agent,
}: {
  s: SettingItem;
  choices?: string[];
  lit?: boolean;
  after?: ReactNode;
  agent?: string;
}) {
  const set = useWrite('setting.set');
  const [open, setOpen] = useState(false);
  const failed = set.error;
  useEffect(() => {
    if (failed) toast(why(failed), { tone: 'warning' });
  }, [failed]);
  const put = (value: unknown) => set.mutate({ key: s.key, value, agent });
  const differ = s.differ ?? [];
  const end = agent ? (
    s.differs && <ResetButton busy={set.isPending} reset={() => set.mutate({ key: s.key, agent, reset: true })} />
  ) : differ.length ? (
    <button type="button" onClick={() => setOpen(!open)} className="flex items-center gap-1 text-accent hover:text-fg">
      {differ.length} {differ.length === 1 ? 'agent differs' : 'agents differ'}
      {open ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
    </button>
  ) : s.widens ? (
    <span title="Locked for agents" className="text-muted">
      <Lock size={14} aria-label="Locked for agents" />
    </span>
  ) : undefined;
  return (
    <>
      <Row id={rowId(s.key)} label={s.label} end={end} lit={lit}>
        <Control s={s} choices={choices} busy={set.isPending} put={put} />
        {after && <span className="text-muted">{after}</span>}
      </Row>
      {open && <Differ keys={differ} />}
    </>
  );
}

function Control({ s, choices, busy, put }: { s: SettingItem; choices?: string[]; busy: boolean; put: (v: unknown) => void }) {
  if (s.kind === 'bool') {
    const on = s.value === true;
    return (
      <button
        type="button"
        role="switch"
        aria-checked={on}
        aria-label={s.label}
        disabled={busy}
        onClick={() => put(!on)}
        className={`flex items-center gap-1 rounded-md outline-none focus-visible:ring-2 focus-visible:ring-accent ${on ? 'text-success' : 'text-muted'}`}
      >
        {on ? <Check size={14} /> : <Minus size={14} />}
        {on ? 'On' : 'Off'}
      </button>
    );
  }
  const list = s.kind === 'choice' ? (s.choices ?? []) : choices;
  if (list) {
    const now = s.value == null ? '' : String(s.value);
    return (
      <div className="w-40">
        <Select aria-label={s.label} value={now} disabled={busy} onChange={(e) => put(e.target.value)}>
          {[...new Set([now, ...list])].map((v) => (
            <option key={v} value={v}>
              {v || 'None'}
            </option>
          ))}
        </Select>
      </div>
    );
  }
  return <Typed s={s} busy={busy} put={put} />;
}

/** An environment variable of an agent: its name and value in code type, read only, with Reset while it differs. */
export function EnvRow({ s, agent }: { s: SettingItem; agent: string }) {
  const set = useWrite('setting.set');
  return (
    <Row
      label={<span className="font-mono">{s.label}</span>}
      end={
        s.differs && (
          <ResetButton
            busy={set.isPending}
            reset={() => set.mutate({ key: s.key, agent, reset: true }, { onError: (e) => toast(why(e), { tone: 'warning' }) })}
          />
        )
      }
    >
      <span className="truncate font-mono text-fg">{s.value == null ? '' : String(s.value)}</span>
    </Row>
  );
}

export function ResetButton({ busy, reset }: { busy: boolean; reset: () => void }) {
  return (
    <button type="button" disabled={busy} onClick={reset} className="flex items-center gap-1 text-accent hover:text-fg disabled:opacity-50">
      <RotateCcw size={14} />
      Reset
    </button>
  );
}

/** A number, a line or a list typed in, saved when it leaves the box or on Enter. */
function Typed({ s, busy, put }: { s: SettingItem; busy: boolean; put: (v: unknown) => void }) {
  const shown = Array.isArray(s.value) ? s.value.join(', ') : s.value == null ? '' : String(s.value);
  const [text, setText] = useState(shown);
  const [was, setWas] = useState(shown);
  if (was !== shown) {
    setWas(shown);
    setText(shown);
  }
  const done = () => {
    const t = text.trim();
    if (t === shown) return;
    if (s.kind === 'int') {
      const n = Number(t);
      if (t !== '' && Number.isInteger(n)) put(n);
      else setText(shown);
    } else
      put(
        s.kind === 'list'
          ? t
              .split(',')
              .map((x) => x.trim())
              .filter(Boolean)
          : t,
      );
  };
  return (
    <div className={s.kind === 'int' ? 'w-24' : 'w-64'}>
      <Input
        aria-label={s.label}
        value={text}
        inputMode={s.kind === 'int' ? 'numeric' : undefined}
        disabled={busy}
        onChange={(e) => setText(e.target.value)}
        onBlur={done}
        onKeyDown={(e) => e.key === 'Enter' && !e.nativeEvent.isComposing && done()}
      />
    </div>
  );
}

/** The agents whose own value differs, under the row. */
function Differ({ keys }: { keys: string[] }) {
  const nameOf = useNameOf();
  return (
    <ul className="flex flex-wrap gap-x-4 gap-y-1 border-b border-border py-2 pl-56 text-sm text-fg">
      {keys.map((k) => (
        <li key={k} className="flex items-center gap-1.5">
          <Mark who={k} />
          {nameOf(k)}
        </li>
      ))}
    </ul>
  );
}
