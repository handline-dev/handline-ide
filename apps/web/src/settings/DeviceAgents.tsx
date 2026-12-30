// The agents running on a device, on its page: under their workspaces, each helper under its agent.
import { bytesText, processView } from '@handline/app-core/devices';
import { useAgents, useDirectory, useNameOf, useWrite } from '@handline/app-data';
import { Bot, Hourglass } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { AgentMenu } from '#src/AgentMenu.tsx';
import { chatOf } from '#src/layout/kinds.tsx';
import { DeviceLine, END } from '#src/settings/DeviceLine.tsx';
import { Processes } from '#src/settings/Processes.tsx';
import { agentGroups, sumUse, type AgentRow, type Use } from '#src/settings/data/deviceAgents.ts';
import type { Load } from '#src/settings/data/load.ts';
import { isSpare, type DeviceRow } from '#src/settings/data/devices.ts';
import { Block } from '#src/settings/Meter.tsx';
import { WorkspaceTitle } from '#src/settings/WorkspaceTitle.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Unfold } from '#src/ui/Grow.tsx';
import { UseFigures } from '#src/settings/UseFigures.tsx';

const NO_USE: ReadonlyMap<string, Use> = new Map();

type Stop = { run: (key: string) => void; pending: string | null; busy: boolean };

/** `use`: what each agent takes of the device, read on the master only; without it the rows are names. `load`: each
 * agent's processes, which its row unfolds to. */
export function DeviceAgents({ row, use, load }: { row: DeviceRow; use?: ReadonlyMap<string, Use>; load?: Load }) {
  const directory = useDirectory();
  const nameOf = useNameOf();
  // A new reading does not reorder the rows under the pointer, where it would put another agent's menu or Stop now.
  const [held, setHeld] = useState<string[] | null>(null);
  const keys = row.node?.agents?.keys ?? [];
  const takeBack = useWrite('node.sessions.stop');
  // Sessions the machine's Share no longer allows go on until stopped, each by its row's Stop now.
  const left = new Map((row.node?.unshared_sessions ?? []).map((s) => [s.agent, nameOf(s.person).split(' ')[0]]));
  const node = row.node?.id;
  const leftStop: Stop | undefined = node
    ? {
        run: (key) => takeBack.mutate({ node, agents: [key] }),
        pending: takeBack.isPending ? (takeBack.variables?.agents[0] ?? null) : null,
        busy: takeBack.isPending,
      }
    : undefined;
  const groups = agentGroups({ directory, keys, use: use ?? NO_USE, nameOf, held });
  const total = sumUse(keys.map((k) => ({ use: use?.get(k) })));
  // Null for an offline device, or one whose agents the caller may not see.
  if (!row.node?.agents) return null;
  return (
    <Block
      icon={<Bot size={16} />}
      title={keys.length > 0 ? `Agents · ${keys.length} running` : 'Agents'}
      action={
        total && (
          <span className="ml-auto text-xs font-normal text-muted tabular-nums">
            CPU {Math.round(total.cpu_pct)}% · {bytesText(total.rss_bytes)}
          </span>
        )
      }
    >
      {groups.length > 0 && (
        <div
          className="flex flex-col gap-4 px-4 py-3"
          onPointerEnter={() => setHeld(groups.flatMap((g) => g.rows.flatMap((r) => [r.key, ...r.helpers.map((h) => h.key)])))}
          onPointerLeave={() => setHeld(null)}
        >
          {groups.map((g) => (
            <div key={g.workspace?.key ?? ''} className="flex flex-col">
              {g.workspace && (
                <WorkspaceTitle ws={g.workspace.key} name={g.workspace.name}>
                  <span className="font-normal text-muted tabular-nums">{g.running}</span>
                  {use && (
                    <span className="ml-auto flex gap-3">
                      <UseFigures use={sumUse(g.rows.map((r) => ({ use: r.total })))} />
                      <span className={END} />
                    </span>
                  )}
                </WorkspaceTitle>
              )}
              {g.rows.map((r) => (
                <Agent
                  key={r.key}
                  r={r}
                  workspace={g.workspace?.name}
                  read={!!use}
                  load={load}
                  stop={left.has(r.key) ? leftStop : undefined}
                  left={left.get(r.key)}
                />
              ))}
            </div>
          ))}
        </div>
      )}
      {keys.length === 0 && (
        <p className="px-4 py-3 text-sm text-muted">{isSpare(row) ? 'No workspace on this Mac' : 'No agents running'}</p>
      )}
    </Block>
  );
}

type Shared = { workspace?: string; read: boolean; stop?: Stop; left?: string };

/** An agent's row with its helpers' use in it, then each helper's own. It unfolds to its heaviest processes, its helpers' among them. Its
 *  Stop now stops that agent alone. */
function Agent({ r, load, ...shared }: { r: AgentRow; load?: Load } & Shared) {
  const [open, setOpen] = useState(false);
  const n = r.helpers.length;
  return (
    <div className="flex flex-col border-b border-border last:border-b-0">
      <div className={`flex flex-col ${n > 0 ? 'border-b border-border' : ''}`}>
        <Line
          of={r.key}
          name={r.name}
          use={r.total}
          {...shared}
          stop={r.running ? shared.stop : undefined}
          fold={load && { open, toggle: () => setOpen(!open) }}
        >
          <span className={`truncate ${r.running ? '' : 'text-muted'}`}>
            {r.name}
            {shared.left && ` · ${shared.left}`}
          </span>
          {n > 0 && (
            <span className="shrink-0 rounded-full bg-surface px-2 text-xs leading-5 text-muted tabular-nums">
              {n} {n === 1 ? 'helper' : 'helpers'}
            </span>
          )}
        </Line>
        {load && (
          <Unfold open={open}>
            <Processes of={processView.runningOf(load.processes, r.key)} />
          </Unfold>
        )}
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

/** An agent's line with its right-click menu, the sidebar's. */
function Menued({ of, children }: { of: string; children: ReactNode }) {
  const view = useAgents().data?.agents.find((a) => a.key === of);
  if (!view) return children;
  return (
    <AgentMenu agent={view} opens={chatOf(of)} onShow={() => undefined}>
      <div>{children}</div>
    </AgentMenu>
  );
}

type LineProps = { of: string; name: string; use: Use | undefined; fold?: { open: boolean; toggle: () => void }; children: ReactNode };

function Line({ of, name, use, fold, workspace, read, stop, left, children }: LineProps & Shared) {
  const stopping = stop?.pending === of;
  const meta = left && (
    <span className="flex shrink-0 items-center gap-1 text-xs text-warning-text">
      <Hourglass size={12} />
      Not shared · running from before
    </span>
  );
  const button = stop && (
    <Button
      size="sm"
      busy={stopping}
      disabled={stop.busy}
      onClick={() => stop.run(of)}
      aria-label={`Stop ${workspace ? `${workspace}/` : ''}${name}`}
    >
      Stop now
    </Button>
  );
  return (
    <Menued of={of}>
      <DeviceLine
        use={use}
        read={read}
        fold={fold}
        end={
          <span className="flex items-center gap-2">
            {meta}
            {button}
          </span>
        }
        className="pl-6"
      >
        {children}
      </DeviceLine>
    </Menued>
  );
}
