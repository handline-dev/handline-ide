// The agents running on a device, on its page: under their workspaces, each helper under its agent.
import { bytesText } from '@handline/app-core/devices';
import { useDirectory, useNameOf } from '@handline/app-data';
import { useState, type ReactNode } from 'react';
import { agentGroups, sumUse, type AgentRow, type Use } from '#src/settings/data/deviceAgents.ts';
import type { DeviceRow } from '#src/settings/data/devices.ts';
import { WorkspaceTitle } from '#src/settings/WorkspaceTitle.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Bar } from '#src/ui/Meter.tsx';

/** An agent's bar is amber once it takes more than this share of the device. */
const HEAVY_PCT = 25;
const NO_USE: ReadonlyMap<string, Use> = new Map();

type Stop = { run: (key: string) => void; pending: string | null; busy: boolean };

/** `use`: what each agent takes of the device, read on the master only; without it the rows are names. `stop`: closes an agent from its row. */
export function DeviceAgents({ row, use, stop }: { row: DeviceRow; use?: ReadonlyMap<string, Use>; stop?: Stop }) {
  const directory = useDirectory();
  const nameOf = useNameOf();
  // A new reading does not reorder the rows under the pointer, where it would put another agent's Stop.
  const [held, setHeld] = useState<string[] | null>(null);
  const keys = row.node?.agents?.keys ?? [];
  const groups = agentGroups({ directory, keys, use: use ?? NO_USE, nameOf, held });
  const total = sumUse(keys.map((k) => ({ use: use?.get(k) })));
  // Null for an offline device, or one whose agents the caller may not see.
  if (!row.node?.agents) return null;
  return (
    <section className="flex flex-col gap-4">
      <h2 className="flex items-center justify-between gap-4 text-xs font-medium text-muted tabular-nums">
        <span>{keys.length > 0 ? `Agents · ${keys.length} running` : 'Agents'}</span>
        {total && (
          <span>
            CPU {Math.round(total.cpu_pct)}% · {bytesText(total.rss_bytes)}
          </span>
        )}
      </h2>
      {groups.length > 0 && (
        <div
          className="flex flex-col gap-4"
          onPointerEnter={() => setHeld(groups.flatMap((g) => g.rows.flatMap((r) => [r.key, ...r.helpers.map((h) => h.key)])))}
          onPointerLeave={() => setHeld(null)}
        >
          {groups.map((g) => (
            <div key={g.workspace?.key ?? ''} className="flex flex-col">
              {g.workspace && (
                <WorkspaceTitle ws={g.workspace.key} name={g.workspace.name}>
                  <span className="font-normal text-muted tabular-nums">{g.running}</span>
                </WorkspaceTitle>
              )}
              {g.rows.map((r) => (
                <Agent key={r.key} r={r} workspace={g.workspace?.name} read={!!use} stop={stop} />
              ))}
            </div>
          ))}
        </div>
      )}
      {keys.length === 0 && <p className="text-sm text-muted">No agents running</p>}
    </section>
  );
}

type Shared = { workspace?: string; read: boolean; stop?: Stop };

/** An agent's row with its helpers' use in it, then each helper's own. Its Stop closes the agent alone. */
function Agent({ r, ...shared }: { r: AgentRow } & Shared) {
  const n = r.helpers.length;
  return (
    <div className="flex flex-col border-b border-border">
      <div className={`flex flex-col ${n > 0 ? 'border-b border-border' : ''}`}>
        <Line of={r.key} name={r.name} use={r.total} {...shared} read={shared.read && r.running} stop={r.running ? shared.stop : undefined}>
          <span className={`truncate ${r.running ? '' : 'text-muted'}`}>{r.name}</span>
          {n > 0 && (
            <span className="shrink-0 rounded-full bg-surface px-2 text-xs leading-5 text-muted tabular-nums">
              {n} {n === 1 ? 'helper' : 'helpers'}
            </span>
          )}
        </Line>
      </div>
      {r.helpers.map((h) => (
        <Line key={h.key} of={h.key} name={h.name} use={h.use} {...shared}>
          <span aria-hidden className="-mt-4 ml-2 h-5 w-2 shrink-0 rounded-bl-sm border-b border-l border-border" />
          <span className="truncate text-muted">{h.name}</span>
        </Line>
      ))}
    </div>
  );
}

/** Stop waits for the pointer or the keyboard where there is a pointer, and always shows on a touch screen. */
const ON_ROW = '[@media(hover:hover)]:[.group:not(:hover)_&:not(:focus-visible)]:opacity-0!';

function Line({
  of,
  name,
  use,
  workspace,
  read,
  stop,
  children,
}: { of: string; name: string; use: Use | undefined; children: ReactNode } & Shared) {
  const stopping = stop?.pending === of;
  return (
    <div className={`group flex h-9 items-center gap-3 pl-6 text-sm ${stop ? 'hover:bg-hover/15' : ''}`}>
      <span className="flex min-w-0 flex-1 items-center gap-2">{children}</span>
      {read && (
        <>
          <span className="flex w-32 shrink-0">
            <Bar pct={use?.cpu_pct ?? 0} tone={(use?.cpu_pct ?? 0) > HEAVY_PCT ? 'warn' : 'ok'} />
          </span>
          <span className="w-14 shrink-0 text-right text-muted tabular-nums">{use ? `${Math.round(use.cpu_pct)}%` : '–'}</span>
          <span className="w-16 shrink-0 text-right text-muted tabular-nums">{use ? bytesText(use.rss_bytes) : '–'}</span>
        </>
      )}
      {stop && (
        <Button
          size="sm"
          className={`text-danger! ${stopping ? '' : ON_ROW}`}
          busy={stopping}
          disabled={stop.busy}
          onClick={() => stop.run(of)}
          aria-label={`Stop ${workspace ? `${workspace}/` : ''}${name}`}
        >
          Stop
        </Button>
      )}
    </div>
  );
}
