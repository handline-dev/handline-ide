// One setting of the registry (settings.list) as a flat row: its name, its control by kind, and at the right either how many agents
// differ (opening their list).
import { effortLabel } from '@handline/app-core/shared';
import { useNameOf, useWrite, type ReadResult } from '@handline/app-data';
import { ChevronDown, ChevronRight, RotateCcw } from 'lucide-react';
import { useRef, useState, type ReactNode } from 'react';
import { SwitchLine, useSwitchAsk } from '#src/chat/agent/SettingSwitch.tsx';
import { ModelSelect } from '#src/models/ModelSelect.tsx';
import { AgentSelect, landNote } from '#src/settings/AgentSelect.tsx';
import { Input, Select } from '#src/ui/Field.tsx';
import { InfoTip } from '#src/ui/InfoTip.tsx';
import { Mark } from '#src/ui/Face.tsx';
import { Toggle } from '#src/ui/Toggle.tsx';

export type SettingItem = NonNullable<ReadResult<'settings.list'>['data']>['settings'][number];

/** A row's frame: its name (and a muted line under it) at the left, its control and end at the right; `id` lets Cmd-K scroll to it. */
export function Row({
  id,
  label,
  note,
  children,
  end,
  lit,
}: {
  id?: string;
  label: ReactNode;
  note?: ReactNode;
  children: ReactNode;
  end?: ReactNode;
  lit?: boolean;
}) {
  return (
    <div id={id} className={`flex min-h-11 items-center gap-4 px-4 py-2.5 transition-colors duration-700 ${lit ? 'bg-selected' : ''}`}>
      <div className="min-w-0 flex-1 text-sm text-fg">
        {label}
        {note && <p className="text-xs text-muted">{note}</p>}
      </div>
      <div className="flex min-w-0 items-center justify-end gap-2 text-sm">{children}</div>
      {end && <div className="flex shrink-0 items-center text-sm">{end}</div>}
    </div>
  );
}

/** A titled group of rows: its icon and title above a white card, its rows split by thin lines; `about` is one line under the title. */
export function Section({ title, icon, about, children }: { title: string; icon?: ReactNode; about?: ReactNode; children: ReactNode }) {
  return (
    <section className="flex flex-col gap-2">
      <div className="flex flex-col gap-0.5 px-1">
        <h2 className="flex items-center gap-2 text-base font-semibold text-fg">
          {icon && <span className="text-muted">{icon}</span>}
          {title}
        </h2>
        {about && <p className="text-sm text-muted">{about}</p>}
      </div>
      <div className="flex flex-col divide-y divide-border rounded-xl border border-border bg-bg">{children}</div>
    </section>
  );
}

export const rowId = (key: string) => `setting-${key}`;

/** "2 agents differ", or for a rule an agent does not keep (a workspace's), "2 workspaces differ". */
const differWords = (s: SettingItem, n: number) => {
  const who = s.scopes.includes('agent') ? 'agent' : 'workspace';
  return `${n} ${who}${n === 1 ? ' differs' : 's differ'}`;
};

/** When a change reaches a running session, from the list's effect; none for one read as it goes. */
const EFFECT: Record<SettingItem['effect'], string | undefined> = {
  next_session: 'Applies from the next fresh session',
  told: 'Running sessions are told',
  none: undefined,
};

/** What a row says behind its (i). */
const ABOUT: Record<string, string> = {
  compact_at_task_end:
    // eslint-disable-next-line handline/copy -- the owner-approved words
    'When its context fills up, the agent finishes the task it is on, then compacts. Messages sent meanwhile wait for the fresh session.',
};

/** `agents`: the workspace's agents, for a rule that names one of them. `lit`: Cmd-K opened Settings at it.
 *  `agent` or `workspace`: the row is that scope's own value, marked Changed with Reset while it differs from the default. */
export function RegistryRow(props: Parameters<typeof PlainRow>[0]) {
  const { s, agent } = props;
  return agent && (s.key === 'model' || s.key === 'effort') ? <SwitchRow {...props} agent={agent} /> : <PlainRow {...props} />;
}

/** An agent's own model or effort: a change under a running session is a switch, a Reset too, and the row shows what runs meanwhile. */
function SwitchRow(props: Parameters<typeof PlainRow>[0] & { agent: string }) {
  const { s, agent } = props;
  const sw = useSwitchAsk(agent);
  const key = s.key as 'model' | 'effort';
  // Both changed at once say it once, on the model's row.
  const says = key === 'model' ? !!sw.switch?.model : !!sw.switch?.effort && !sw.switch.model;
  const running = sw[key];
  // A value being switched is not marked Changed and has no Reset: what shows is still what runs, and Cancel is the way back.
  const shown = sw.held ? { ...s, value: running ?? '', differs: s.differs && !sw.switch?.[key] } : s;
  return (
    <PlainRow
      {...props}
      s={shown}
      line={says && sw.switch?.step !== 'failed' ? <SwitchLine agent={agent} /> : undefined}
      ask={(anchor, value, write) => void sw.pick(anchor, { [key]: value || 'default' }, write)}
    />
  );
}

function PlainRow({
  line,
  ask,
  s,
  agents,
  lit,
  agent,
  workspace,
  words,
}: {
  s: SettingItem;
  /** The page's own name and one line for the row, where the registry's label is too short to say what it does. */
  words?: { label: string; note: string };
  agents?: string[];
  lit?: boolean;
  agent?: string;
  workspace?: string;
  /** In place of the row's note. */
  line?: ReactNode;
  /** A change goes through this first. */
  ask?: (anchor: HTMLElement | null, value: string, write: () => void) => void;
}) {
  const set = useWrite('setting.set');
  const [open, setOpen] = useState(false);
  const row = useRef<HTMLDivElement>(null);
  const change = (value: string, write: () => void) => (ask ? ask(row.current, value, write) : write());
  const put = (value: unknown) => change(String(value), () => set.mutate({ key: s.key, value, agent, workspace }));
  const reset = () => change(String(s.default ?? ''), () => set.mutate({ key: s.key, agent, workspace, reset: true }));
  // Nobody picked is the default where the cluster names nobody: a value of its own would read as Changed. Over a cluster's agent it is one.
  const pickAgent = (value: string) => (value || s.default ? put(value) : set.mutate({ key: s.key, workspace, reset: true }));
  const label = words?.label ?? s.label;
  const differ = s.differ ?? [];
  const end =
    agent || workspace ? (
      s.differs && (
        <span className="flex items-center gap-3">
          <span className="text-xs text-muted">Changed</span>
          <ResetButton busy={set.isPending} reset={reset} />
        </span>
      )
    ) : differ.length ? (
      <button type="button" onClick={() => setOpen(!open)} className="flex items-center gap-1 text-accent hover:text-fg">
        {differWords(s, differ.length)}
        {open ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
      </button>
    ) : undefined;
  return (
    <>
      <Row
        id={rowId(s.key)}
        label={
          <span className="flex items-center gap-1.5">
            <span title={EFFECT[s.effect]}>{label}</span>
            {ABOUT[s.key] && <InfoTip label={`About ${label}`}>{ABOUT[s.key]}</InfoTip>}
          </span>
        }
        note={line ?? words?.note ?? (s.key === 'land_by' && agents ? landNote(s.value) : undefined)}
        end={end}
        lit={lit}
      >
        <div ref={row} className="flex min-w-0 items-center">
          {agents ? (
            <AgentSelect s={s} workspace={workspace} agents={agents} busy={set.isPending} pick={pickAgent} />
          ) : (
            <Control s={s} agent={agent} busy={set.isPending} put={put} />
          )}
        </div>
      </Row>
      {open && <Differ keys={differ} agents={s.scopes.includes('agent')} />}
    </>
  );
}

function Control({ s, agent, busy, put }: { s: SettingItem; agent?: string; busy: boolean; put: (v: unknown) => void }) {
  if (s.kind === 'bool') {
    const on = s.value === true;
    return <Toggle label={s.label} on={on} disabled={busy} onChange={(v) => put(v)} />;
  }
  const now = s.value == null ? '' : String(s.value);
  if (s.key === 'model') return <ModelSelect label={s.label} agent={agent} value={now} disabled={busy} onPick={put} />;
  if (s.kind === 'choice') {
    const list = (s.choices ?? []).map(String);
    return (
      <Select aria-label={s.label} wrap="w-40" value={now} disabled={busy} onChange={(e) => put(e.target.value)}>
        {[...new Set([now, ...list])].map((v) => (
          <option key={v} value={v}>
            {v && s.key === 'effort' ? effortLabel(v) : v || 'None'}
          </option>
        ))}
      </Select>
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
      end={s.differs && <ResetButton busy={set.isPending} reset={() => set.mutate({ key: s.key, agent, reset: true })} />}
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
        // eslint-disable-next-line kept/use-kept -- saved or dropped on blur, so leaving the tab leaves nothing unsaved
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

/** The agents (or for a rule, the workspaces) whose own value differs, under the row. */
function Differ({ keys, agents }: { keys: string[]; agents: boolean }) {
  const nameOf = useNameOf();
  return (
    <ul className="flex flex-wrap gap-x-4 gap-y-1 px-4 py-2 text-sm text-fg">
      {keys.map((k) => (
        <li key={k} className="flex items-center gap-1.5">
          {agents && <Mark who={k} />}
          {agents ? nameOf(k) : k}
        </li>
      ))}
    </ul>
  );
}
