// What this machine's agents use now: its totals, each workspace with its agents under it, then Handline and the rest, as shares of the
// whole machine. The heaviest workspace opens with the list. An agent opens its chat by the app's one scheme.
import { bytesText, processView } from '@handline/app-core/devices';
import { useDirectory, useDirectoryReady, useNameOf, useRead } from '@handline/app-data';
import type { Node } from '@handline/client';
import { ChevronRight, Laptop } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { useMasterWord } from '#src/connection/PlaceWord.tsx';
import { chatOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { agentGroups, sumUse, type AgentGroup, type Use } from '#src/settings/data/deviceAgents.ts';
import { MASTER } from '#src/settings/data/devices.ts';
import { useLoad, type Load, type Part } from '#src/settings/data/load.ts';
import { openSettings } from '#src/settings/open.ts';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { FoldChevron } from '#src/ui/FoldChevron.tsx';
import { Unfold } from '#src/ui/Grow.tsx';
import { HoverCard } from '#src/ui/HoverCard.tsx';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';
import { PartMark } from '#src/ui/PartMark.tsx';
import { UseFigures } from '#src/settings/UseFigures.tsx';
import { WorkspaceMark } from '#src/workspace/WorkspaceMark.tsx';

const LINE = 'flex h-8 w-full shrink-0 items-center gap-2 px-2 text-left text-sm';
const PARTS = [
  ['Handline', 'handline'],
  ['Other', 'other'],
] as const;

export function LoadList({ close }: { close: () => void }) {
  const load = useLoad({ fresh: true });
  const directory = useDirectory();
  const ready = useDirectoryReady();
  const machine = useRead('node.status', {}).data?.nodes.find((n) => n.self);
  const details = () => {
    close();
    openSettings({ section: 'devices', device: MASTER });
  };
  if (!load) return <p className="w-80 px-2 py-1.5 text-sm text-muted">Reading…</p>;
  return (
    <div className="flex max-h-120 w-80 flex-col">
      <Machine machine={machine} />
      {load.agents.size === 0 && <p className="px-2 py-1.5 text-sm text-muted">No agents running</p>}
      {/* Drawn once the agents and workspaces are read: the heaviest is picked from them. */}
      {load.agents.size > 0 && ready && <Workspaces load={load} directory={directory} />}
      <div className="mt-2 flex shrink-0 flex-col">
        {PARTS.map(([part, key]) => (
          <PartRow key={part} part={part} use={load[key]} />
        ))}
      </div>
      <div className="mt-1 flex shrink-0 justify-end border-t border-border pt-2">
        <button type="button" onClick={details} className="flex h-7 items-center gap-1 px-2 text-sm text-accent hover:underline">
          Details
          <ChevronRight size={14} />
        </button>
      </div>
    </div>
  );
}

/** The machine's own reading (node.status), never the sum of its processes' sizes, which shared pages push past the machine's RAM. */
function Machine({ machine }: { machine: Node | undefined }) {
  const { title } = useMasterWord();
  const mem = machine?.mem_pct;
  const all = machine?.ram_total ? bytesText(machine.ram_total) : '';
  return (
    <>
      <p className="flex shrink-0 gap-2 px-2 text-xs text-muted">
        <span className="ml-auto">CPU</span>
        <span className="w-28 text-right">Memory</span>
      </p>
      <p className={LINE}>
        <Laptop size={16} className="shrink-0 text-muted" />
        <span className="min-w-0 flex-1 truncate font-semibold">{title}</span>
        <span className="text-right tabular-nums">{machine ? `${machine.cpu_pct}%` : '–'}</span>
        <span className="w-28 shrink-0 text-right whitespace-nowrap tabular-nums">
          {mem === undefined ? '–' : `${mem}%`}
          {all && ` of ${all}`}
        </span>
      </p>
    </>
  );
}

type Order = { groups: string[]; agents: string[]; open: string | undefined };
const keyOf = (g: AgentGroup) => g.workspace?.key ?? '';
const usedBy = (g: AgentGroup): Use => sumUse(g.rows.map((r) => ({ use: r.total }))) ?? { cpu_pct: 0, rss_bytes: 0 };

/** The workspaces and agents stand as the first reading put them, the heaviest first, so a new one does not move a row under the pointer. */
function Workspaces({ load, directory }: { load: Load; directory: ReturnType<typeof useDirectory> }) {
  const nameOf = useNameOf();
  const groupsIn = (held: readonly string[] | null) =>
    agentGroups({ directory, keys: [...load.agents.keys()], use: load.agents, nameOf, held });
  const [first] = useState<Order>(() => {
    const groups = groupsIn(null).sort((a, b) => usedBy(b).cpu_pct - usedBy(a).cpu_pct || usedBy(b).rss_bytes - usedBy(a).rss_bytes);
    return { groups: groups.map(keyOf), agents: groups.flatMap((g) => g.rows.map((r) => r.key)), open: groups.map(keyOf)[0] };
  });
  const [open, setOpen] = useState<ReadonlySet<string>>(() => new Set(first.open === undefined ? [] : [first.open]));
  const place = (g: AgentGroup) => {
    const at = first.groups.indexOf(keyOf(g));
    return at < 0 ? first.groups.length : at;
  };
  const toggle = (key: string) => setOpen((was) => new Set(was.has(key) ? [...was].filter((k) => k !== key) : [...was, key]));
  return (
    <ScrollFade className="flex min-h-0 flex-1 flex-col">
      {groupsIn(first.agents)
        .sort((a, b) => place(a) - place(b))
        .map((g) => (
          <Workspace key={keyOf(g)} g={g} open={open.has(keyOf(g))} toggle={() => toggle(keyOf(g))}>
            {g.rows.map((r) => (
              <AgentRow key={r.key} agent={r.key} name={r.name} use={r.total} work={processView.heaviestWork(load.processes, r.key)} />
            ))}
          </Workspace>
        ))}
    </ScrollFade>
  );
}

function Workspace({ g, open, toggle, children }: { g: AgentGroup; open: boolean; toggle: () => void; children: ReactNode }) {
  const keep = useKeepPlace(open);
  const name = g.workspace?.name ?? 'No workspace';
  return (
    <div className="flex shrink-0 flex-col border-t border-border">
      <button {...keep} type="button" aria-expanded={open} onClick={toggle} className={`${LINE} hover:bg-hover/30`}>
        <WorkspaceMark ws={keyOf(g)} name={name} />
        <span className="flex min-w-0 flex-1 items-center gap-2">
          <span className="truncate font-semibold">{name}</span>
          <span className="text-muted tabular-nums">{g.rows.length}</span>
          <FoldChevron open={open} />
        </span>
        <UseFigures use={usedBy(g)} />
      </button>
      <Unfold open={open} className="flex flex-col pb-1">
        {children}
      </Unfold>
    </div>
  );
}

function AgentRow({ agent, name, use, work }: { agent: string; name: string; use: Use | undefined; work: string | null }) {
  const open = useOpenable(chatOf(agent));
  return (
    <button type="button" {...open} className={`${LINE} h-7! pl-8! hover:bg-hover/30`}>
      <span className="flex min-w-0 flex-1 items-center gap-2">
        <span className="truncate">{name}</span>
        {work && <span className="shrink-0 text-xs text-muted">{work}</span>}
      </span>
      <UseFigures use={use} />
    </button>
  );
}

/** Handline's own processes, or the rest of the machine: its heaviest on hover. */
function PartRow({ part, use }: { part: 'Handline' | 'Other'; use: Part }) {
  return (
    <HoverCard
      side="right"
      trigger={
        <div className={`${LINE} border-t border-border`}>
          <PartMark part={part} />
          <span className="min-w-0 flex-1 truncate font-semibold">{part}</span>
          <UseFigures use={use} />
        </div>
      }
    >
      <ul className="flex w-72 flex-col text-xs">
        {use.top.slice(0, 8).map((p) => (
          <li key={p.pid} className="flex gap-3 py-0.5">
            <span className="min-w-0 flex-1 truncate font-mono">{p.command}</span>
            <UseFigures use={p} />
          </li>
        ))}
      </ul>
    </HoverCard>
  );
}
