// The status bar's load: an icon that opens what each agent uses now, CPU and memory, heaviest first, under this machine's totals.
// CPU is a share of the whole machine, as its total is, not of one core. A row opens the agent's chat by the app's one scheme. It reads load.get only while open.
import { byLoad, bytesText } from '@handline/app-core/devices';
import { useNameOf, useRead } from '@handline/app-data';
import { Activity } from 'lucide-react';
import { useState, type RefObject } from 'react';
import { chatOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { Popover } from '#src/ui/Popover.tsx';
import { useMasterWord } from '#src/connection/PlaceWord.tsx';
import { HoverCard } from '#src/ui/HoverCard.tsx';
import type { Methods } from '@handline/client';

/** How often the open list reads: about the daemon's own sampling. */
const EVERY_MS = 5000;
const pct = (n: number) => `${Math.round(n)}%`;

export function LoadButton({ bar }: { bar: RefObject<HTMLDivElement | null> }) {
  const [open, setOpen] = useState(false);
  return (
    <Popover
      side="top"
      align="end"
      corner={bar}
      open={open}
      onOpenChange={setOpen}
      trigger={
        <button
          type="button"
          aria-label="What each agent uses"
          title="CPU and memory by agent"
          className="flex h-5 items-center justify-center"
        >
          <Activity size={14} />
        </button>
      }
    >
      {open && <LoadList />}
    </Popover>
  );
}

function LoadList() {
  // The daemon samples every few seconds (every_s); reading as often shows each new sample.
  const load = useRead('load.get', {}, { refetchMs: EVERY_MS }).data;
  const mac = useMasterWord();
  if (!load) return <p className="w-80 px-2 py-1.5 text-sm text-muted">Reading…</p>;
  const m = load.machine;
  const rows = byLoad(load.agents ?? []);
  const cores = Math.max(1, m.cores);
  const groups = [
    { key: 'Handline', g: load.handline },
    { key: 'Other', g: load.other },
  ].filter((x) => !!x.g);
  // The top line is the daemon's sum of the rows under it (agents, Handline, the rest), so they add up.
  const cpu = load.total.cpu_pct / cores;
  const rss = load.total.rss_bytes;
  return (
    <div className="flex max-h-96 w-80 flex-col">
      <p className="flex justify-between px-2 pb-1.5 text-xs text-muted">
        <span>{mac.title}</span>
        <span className="tabular-nums">
          CPU {pct(cpu)} · {bytesText(rss)} of {bytesText(m.ram_total_bytes)}
        </span>
      </p>
      {rows.length > 0 && (
        <p className="flex gap-3 px-2 pb-1 text-xs text-muted">
          <span className="flex-1">Agent</span>
          <span className="w-14 text-right">CPU</span>
          <span className="w-16 text-right">Memory</span>
        </p>
      )}
      {rows.length === 0 && <p className="px-2 py-1.5 text-sm text-muted">No agents running</p>}
      {/* The agents scroll; Handline and the rest stay in view under them. */}
      <div className="flex min-h-0 flex-1 flex-col overflow-y-auto">
        {rows.map((r) => (
          <Row key={r.agent} agent={r.agent} cpu={r.cpu_pct / cores} rss={r.rss_bytes} />
        ))}
      </div>
      {groups.map(({ key, g }) => (
        <GroupRow key={key} name={key} cores={cores} group={g} />
      ))}
    </div>
  );
}

type Group = NonNullable<NonNullable<Methods['load.get']['result']>['handline']>;

/** Handline's own processes, or the rest of the Mac: its sums, and its heaviest processes on hover. */
function GroupRow({ name, cores, group }: { name: string; cores: number; group: Group }) {
  return (
    <HoverCard
      side="right"
      trigger={
        <div className="flex items-center gap-3 border-t border-border px-2 py-1.5 text-sm">
          <span className="min-w-0 flex-1 truncate text-fg">{name}</span>
          <span className="w-14 text-right tabular-nums text-muted">{pct(group.cpu_pct / cores)}</span>
          <span className="w-16 text-right tabular-nums text-muted">{bytesText(group.rss_bytes)}</span>
        </div>
      }
    >
      <ul className="flex w-72 flex-col text-xs">
        {group.top.slice(0, 8).map((p) => (
          <li key={p.pid} className="flex gap-3 py-0.5">
            <span className="min-w-0 flex-1 truncate font-mono">{p.command}</span>
            <span className="w-10 text-right tabular-nums text-muted">{pct(p.cpu_pct / cores)}</span>
            <span className="w-14 text-right tabular-nums text-muted">{bytesText(p.rss_bytes)}</span>
          </li>
        ))}
      </ul>
    </HoverCard>
  );
}

function Row({ agent, cpu, rss }: { agent: string; cpu: number; rss: number }) {
  const name = useNameOf()(agent);
  return (
    <button
      type="button"
      {...useOpenable(chatOf(agent))}
      className="flex items-center gap-3 border-t border-border px-2 py-1.5 text-left text-sm hover:bg-hover/30"
    >
      <span className="min-w-0 flex-1 truncate text-fg">{name}</span>
      <span className="w-14 text-right tabular-nums text-muted">{pct(cpu)}</span>
      <span className="w-16 text-right tabular-nums text-muted">{bytesText(rss)}</span>
    </button>
  );
}
