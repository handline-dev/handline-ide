// The Move window's first screen: the machines that can take the workspace, one picked; the one it is on is listed, dimmed.
import { Check, TriangleAlert } from 'lucide-react';
import type { DeviceRow } from '#src/settings/data/devices.ts';
import { KIND_ICON, KIND_WORD, StateWord } from '#src/settings/DeviceControls.tsx';

function MachineRow({
  r,
  here,
  can,
  on,
  workspace,
  pick,
}: {
  r: DeviceRow;
  /** The workspace is on it now. */
  here: boolean;
  /** Online and on the master's version: it can take the workspace. */
  can: boolean;
  on: boolean;
  workspace: string;
  pick: () => void;
}) {
  const Icon = KIND_ICON[r.kind ?? 'mac'];
  const agents = r.state === 'online' ? r.node?.agents : undefined;
  const cpu = r.state === 'online' ? r.node?.cpu_pct : undefined;
  const load = [agents ? `${agents.total} ${agents.total === 1 ? 'agent' : 'agents'}` : null, cpu != null ? `CPU ${cpu}%` : null].filter(
    Boolean,
  );
  return (
    <button
      type="button"
      role="radio"
      aria-checked={on}
      disabled={!can}
      onClick={pick}
      data-machine={r.id}
      className={`flex min-h-14 w-full items-center gap-3 rounded-md px-3 py-2 text-left text-sm outline-none focus-visible:ring-2 focus-visible:ring-accent ${on ? 'bg-selected' : ''} ${can && !on ? 'hover:bg-hover/30' : ''} ${can ? '' : 'opacity-50'}`}
    >
      <span
        aria-hidden
        className={`flex size-4 shrink-0 items-center justify-center rounded-full border ${on ? 'border-accent bg-accent text-accent-fg' : 'border-border'}`}
      >
        {on && <Check size={12} />}
      </span>
      <Icon size={16} role="img" aria-label={KIND_WORD[r.kind ?? 'mac']} className="shrink-0 text-muted" />
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="truncate font-medium text-fg">{r.name}</span>
        {(here || r.state !== 'online' || r.behind) && (
          <span className="flex items-center gap-2 text-xs text-muted">
            {here ? (
              `${workspace} is here`
            ) : (
              <>
                <StateWord row={r} />
                {r.behind && (
                  <span className="inline-flex items-center gap-1.5 whitespace-nowrap text-warning-text">
                    <TriangleAlert size={12} aria-hidden /> Other version
                  </span>
                )}
              </>
            )}
          </span>
        )}
      </span>
      <span className="shrink-0 whitespace-nowrap text-sm text-muted tabular-nums">{here ? 'Current' : load.join(' · ')}</span>
    </button>
  );
}

export function MovePick({
  rows,
  from,
  free,
  picked,
  workspace,
  pick,
}: {
  rows: DeviceRow[];
  /** The node id of the machine the workspace is on. */
  from: string | null;
  free: DeviceRow[];
  picked: string | null;
  workspace: string;
  pick: (id: string) => void;
}) {
  return (
    <div role="radiogroup" aria-label="Move to" className="flex flex-col gap-1">
      <p className="pb-1 text-sm text-muted">Move to</p>
      {rows.map((r) => (
        <MachineRow
          key={r.id}
          r={r}
          here={r.node?.id === from}
          can={free.includes(r)}
          on={picked === r.id}
          workspace={workspace}
          pick={() => pick(r.id)}
        />
      ))}
    </div>
  );
}
