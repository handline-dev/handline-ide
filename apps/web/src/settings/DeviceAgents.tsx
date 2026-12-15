// The agents running on a device, on its page: under their workspaces, then the workspaces kept there with none running.
import { bytesText } from '@handline/app-core/devices';
import { useDirectory, useNameOf } from '@handline/app-data';
import { useState } from 'react';
import { hotTone } from '#src/settings/ClusterList.tsx';
import { agentGroups, type AgentRow, type Use } from '#src/settings/data/deviceAgents.ts';
import type { DeviceRow } from '#src/settings/data/devices.ts';
import { Button } from '#src/ui/Button.tsx';
import { Bar } from '#src/ui/Meter.tsx';
import { WorkspaceMark } from '#src/workspace/WorkspaceMark.tsx';

/** An agent's bar is full at four cores' work. */
const FULL_CPU_PCT = 400;
const NO_USE: ReadonlyMap<string, Use> = new Map();

type Stop = { run: (key: string) => void; pending: string | null; busy: boolean };

/** `use`: what each agent takes, read on the master only; without it the rows are names. `stop`: closes an agent from its row. */
export function DeviceAgents({ row, use, stop }: { row: DeviceRow; use?: ReadonlyMap<string, Use>; stop?: Stop }) {
  const directory = useDirectory();
  const nameOf = useNameOf();
  // A new reading does not reorder the rows under the pointer, where it would put another agent's Stop.
  const [held, setHeld] = useState<string[] | null>(null);
  const keys = row.load?.agents?.keys ?? [];
  const groups = agentGroups({ directory, keys, use: use ?? NO_USE, nameOf, held });
  const here = directory.workspaces.filter((w) => !!row.node && w.machine === row.node.id);
  const idle = here.filter((w) => !groups.some((g) => g.workspace?.key === w.key));
  const sum = (of: keyof Use) => keys.reduce((t, k) => t + (use?.get(k)?.[of] ?? 0), 0);
  // Null for an offline device: what runs there is not known.
  const read = row.load?.agents;
  if (!read && here.length === 0) return null;
  return (
    <section className="flex flex-col gap-4">
      <h2 className="flex items-center justify-between gap-4 text-xs font-medium text-muted tabular-nums">
        <span>{read ? `Agents · ${keys.length} running` : 'Workspaces'}</span>
        {use && keys.length > 0 && (
          <span>
            CPU {Math.round(sum('cpu_pct'))}% · {bytesText(sum('rss_bytes'))}
          </span>
        )}
      </h2>
      {groups.length > 0 && (
        <div
          className="flex flex-col gap-4"
          onPointerEnter={() => setHeld(groups.flatMap((g) => g.rows.map((r) => r.key)))}
          onPointerLeave={() => setHeld(null)}
        >
          {groups.map((g) => (
            <div key={g.workspace?.key ?? ''} className="flex flex-col">
              {g.workspace && (
                <h3 className="flex items-center gap-2 border-b border-border pb-2 text-sm font-semibold text-fg">
                  <WorkspaceMark ws={g.workspace.key} name={g.workspace.name} />
                  <span className="truncate">{g.workspace.name}</span>
                  <span className="font-normal text-muted tabular-nums">{g.rows.length}</span>
                </h3>
              )}
              {g.rows.map((r) => (
                <Row key={r.key} r={r} workspace={g.workspace?.name} read={!!use} stop={stop} />
              ))}
            </div>
          ))}
        </div>
      )}
      {idle.length > 0 && (
        <p className="flex flex-wrap items-center gap-x-4 gap-y-2 text-sm text-muted">
          {idle.map((w) => (
            <span key={w.key} className="flex min-w-0 items-center gap-2">
              <WorkspaceMark ws={w.key} name={w.name} />
              <span className="truncate">{w.name}</span>
            </span>
          ))}
          {read && <span>· none running</span>}
        </p>
      )}
    </section>
  );
}

/** Stop waits for the pointer or the keyboard where there is a pointer, and always shows on a touch screen. */
const ON_ROW = '[@media(hover:hover)]:[.group:not(:hover)_&:not(:focus-visible)]:opacity-0!';

function Row({ r, workspace, read, stop }: { r: AgentRow; workspace?: string; read: boolean; stop?: Stop }) {
  const stopping = stop?.pending === r.key;
  const cpu = r.use && Math.round(r.use.cpu_pct);
  const share = ((cpu ?? 0) / FULL_CPU_PCT) * 100;
  return (
    <div className="group flex h-9 items-center gap-3 border-b border-border pl-6 text-sm hover:bg-hover/30">
      <span className="min-w-0 flex-1 truncate">{r.name}</span>
      {read && (
        <>
          <span className="flex w-32 shrink-0">{r.use && <Bar pct={share} tone={hotTone(share)} />}</span>
          <span className="w-14 shrink-0 text-right text-muted tabular-nums">{cpu === undefined ? '–' : `${cpu}%`}</span>
          <span className="w-16 shrink-0 text-right text-muted tabular-nums">{r.use ? bytesText(r.use.rss_bytes) : '–'}</span>
        </>
      )}
      {stop && (
        <Button
          size="sm"
          className={`text-danger! ${stopping ? '' : ON_ROW}`}
          busy={stopping}
          disabled={stop.busy}
          onClick={() => stop.run(r.key)}
          aria-label={`Stop ${workspace ? `${workspace}/` : ''}${r.name}`}
        >
          Stop
        </Button>
      )}
    </div>
  );
}
