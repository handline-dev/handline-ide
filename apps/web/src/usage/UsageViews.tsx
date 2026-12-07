import { Bar } from '#src/ui/Meter.tsx';
import { Unfold } from '#src/ui/Grow.tsx';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { MachinesOf } from '#src/connection/PlaceWord.tsx';
import { pct } from '#src/format/count.ts';
// Under the Usage graph, one of four views at a time: the accounts, who used it (by agent), which models used it (each agent's use under
// the model it runs on now), and the cost per day stacked by agent. The figures are the daemon's (stats.get, stats.outlook).
import { costByAgent, nameOf, ownerOf, planUsd, spentText, weekBudgets, type Directory } from '@handline/app-core';
import type { Stats } from '@handline/client';
import { useAgents, useDirectory, useOutlook, useStats } from '@handline/app-data';
import { Bot, ChartColumn, ChevronRight, Cpu, Info, UserRound } from 'lucide-react';
import { HoverCard } from '#src/ui/HoverCard.tsx';
import { useState, type ReactNode } from 'react';
import { useTabState } from '#src/persist/tabState.ts';

/** The colours that tell agents apart in a stack (the chart series). */
const SERIES = ['bg-series-1', 'bg-series-2', 'bg-series-3', 'bg-series-4', 'bg-series-5', 'bg-series-6'];

export const VIEWS = ['accounts', 'agents', 'models', 'cost'] as const;
export type View = (typeof VIEWS)[number];
/** Each view's icon in the switch. */
export const VIEW_ICON: Record<View, ReactNode> = {
  accounts: <UserRound size={12} />,
  agents: <Bot size={12} />,
  models: <Cpu size={12} />,
  cost: <ChartColumn size={12} />,
};
export const VIEW_WORD: Record<View, string> = { accounts: 'Accounts', agents: 'Agents', models: 'Models', cost: 'Cost per day' };

export type Win = Stats['window'];
export const WINDOWS: readonly Win[] = ['24h', '7d'];

/** A list's rows while it loads: the shape of a name and a bar each, pulsing. */
export function RowsLoading({ rows = 5 }: { rows?: number }) {
  return (
    <div className="flex flex-col" aria-busy="true" aria-label="Loading">
      {Array.from({ length: rows }, (_, i) => (
        <div key={i} className="flex h-14 animate-pulse items-center gap-4 border-b border-border">
          <div className="flex w-44 flex-col gap-1.5">
            <span className="h-3 w-24 rounded-sm bg-surface" />
            <span className="h-2.5 w-16 rounded-sm bg-surface" />
          </div>
          <span className="h-1.5 flex-1 rounded-full bg-surface" />
          <span className="h-3 w-24 rounded-sm bg-surface" />
        </div>
      ))}
    </div>
  );
}

/** A row of a ranked list: its name, the figures, and a bar of its share. */
function Ranked({
  name,
  sub,
  place,
  figures,
  fill,
  tone = 'bg-accent',
  parts,
}: {
  name: ReactNode;
  sub?: string;
  /** The machines that spent it, under the name. */
  place?: ReactNode;
  figures: string;
  fill: number;
  tone?: string;
  /** Rows under it, each a name and its figures in the same column. */
  parts?: { name: string; figures: string }[];
}) {
  return (
    <div className="flex flex-col border-b border-border py-2 text-sm">
      <div className="flex items-center gap-4">
        <div className="flex w-44 min-w-0 flex-col">
          <span className="truncate text-fg">{name}</span>
          {sub && <span className="text-xs text-muted">{sub}</span>}
          {place}
        </div>
        <Bar pct={Math.min(1, fill) * 100} fill={tone} />
        <span className="w-36 shrink-0 text-right text-muted tabular-nums">{figures}</span>
      </div>
      {parts?.map((p) => (
        <div key={p.name} className="flex gap-4 pl-3 text-xs text-muted">
          <span className="min-w-0 flex-1 break-all">{p.name}</span>
          <span className="shrink-0 text-right tabular-nums">{p.figures}</span>
        </div>
      ))}
    </div>
  );
}

/** Calls of no agent: the founder's own sessions and the usage poll. */
const NO_AGENT = 'Your own sessions';

type Use = { cost: number; week: number | null };
const add = (a: Use, b: { cost: number; week_pct: number | null }): Use => ({
  cost: a.cost + b.cost,
  week: b.week_pct === null ? a.week : (a.week ?? 0) + b.week_pct,
});
const size = (u: Use) => u.week ?? u.cost;

/** Who used it in the window, as a tree: each team (an agent and the agents named under it, `handline` and `handline.*`) with its total,
 * and under it each agent with its total and a row per account it ran on. A team opens and closes. */
export function ByAgent({ win }: { win: Win }) {
  const s = useStats(win).data;
  const [shut, setShut] = useTabState<string[]>('shut', []);
  const keep = useKeepPlace(shut);
  const dir = useDirectory();
  type Agent = Use & { name: string; accounts: { account: string; use: Use }[]; machines: Set<string> };
  const agents = new Map<string, Agent>();
  // Plan money: each line's week share of its account's weekly budget, not the calls' list price.
  const budgets = weekBudgets(useOutlook('7d').data?.budget);
  for (const line of s?.use ?? []) {
    const u = { ...line, cost: planUsd(line.week_pct, budgets.get(line.account)) };
    // A temp's use counts under its agent, so the agent has one row, not one per session.
    const name = u.agent ? ownerOf(dir, u.agent) : NO_AGENT;
    const a = agents.get(name) ?? { name, cost: 0, week: null, accounts: [], machines: new Set<string>() };
    Object.assign(a, add(a, u));
    // use has a row per machine: an account the agent spent on from two machines is one entry with both summed.
    const held = a.accounts.find((x) => x.account === u.account);
    if (held) held.use = add(held.use, u);
    else a.accounts.push({ account: u.account, use: add({ cost: 0, week: null }, u) });
    if (u.node) a.machines.add(u.node);
    agents.set(name, a);
  }
  // A team is the agent's workspace, by name; an agent the lists do not hold yet stands as its own.
  const workspaceOf = (key: string) => {
    const ws = dir.agents.find((x) => x.key === key)?.workspace;
    return dir.workspaces.find((w) => w.key === ws)?.name ?? nameOf(dir, key);
  };
  const teams = new Map<string, Use & { agents: Agent[] }>();
  for (const a of agents.values()) {
    const team = a.name === NO_AGENT ? NO_AGENT : workspaceOf(a.name);
    const t = teams.get(team) ?? { cost: 0, week: null, agents: [] };
    t.cost += a.cost;
    if (a.week !== null) t.week = (t.week ?? 0) + a.week;
    t.agents.push(a);
    teams.set(team, t);
  }
  // The use of no agent is one plain row at the end, not a team.
  const mine = teams.get(NO_AGENT);
  teams.delete(NO_AGENT);
  const ordered = [...teams].sort((x, y) => size(y[1]) - size(x[1]));
  const top = Math.max(1e-9, ...ordered.map(([, t]) => size(t)));
  const figures = (u: Use) => spentText({ weekPct: u.week, cost: u.cost });
  return (
    <div className="flex flex-col gap-2">
      {!s && <RowsLoading />}
      {s && !ordered.length && <p className="text-sm text-muted">Nothing used in this window.</p>}
      <div className="flex flex-col">
        {ordered.map(([team, t]) => {
          const open = !shut.includes(team);
          return (
            <div key={team} className="flex flex-col">
              <button
                type="button"
                {...keep}
                aria-expanded={open}
                onClick={() => setShut((x) => (x.includes(team) ? x.filter((n) => n !== team) : [...x, team]))}
                className="flex items-center gap-1 text-left hover:bg-hover/30"
              >
                <ChevronRight size={14} className={`shrink-0 text-muted transition-transform ${open ? 'rotate-90' : ''}`} />
                <div className="min-w-0 flex-1">
                  <Ranked name={<span className="font-medium">{team}</span>} figures={figures(t)} fill={size(t) / top} />
                </div>
              </button>
              <Unfold open={open}>
                {t.agents
                  .sort((x, y) => size(y) - size(x))
                  .map((a) => (
                    <div key={a.name} className="pl-5">
                      <Ranked
                        name={nameOf(dir, a.name) === team ? `${team} (itself)` : nameOf(dir, a.name)}
                        parts={a.accounts
                          .sort((x, y) => size(y.use) - size(x.use))
                          .map((c) => ({ name: c.account, figures: figures(c.use) }))}
                        place={<MachinesOf ids={[...a.machines]} />}
                        figures={figures(a)}
                        fill={size(a) / top}
                        tone="bg-muted"
                      />
                    </div>
                  ))}
              </Unfold>
            </div>
          );
        })}
      </div>
      {mine && (
        <div className="pl-5" title="Your Claude sessions outside any agent, and the usage poll">
          <Ranked
            name={NO_AGENT}
            sub="Outside any agent, and the usage poll"
            figures={figures(mine)}
            fill={size(mine) / top}
            tone="bg-muted"
          />
        </div>
      )}
    </div>
  );
}

/** Which models used it: each agent's use put under the model it runs on now (the daemon does not record a model per call). */
export function ByModel({ win }: { win: Win }) {
  const s = useStats(win).data;
  const agents = useAgents().data?.agents ?? [];
  const modelOf = new Map(agents.map((a) => [a.key, [a.model, a.effort].filter(Boolean).join(' ') || 'Unknown']));
  const by = new Map<string, { cost: number; week: number | null; agents: Set<string>; machines: Set<string> }>();
  for (const u of s?.use ?? []) {
    const m = modelOf.get(u.agent) ?? 'Unknown';
    const v = by.get(m) ?? { cost: 0, week: null, agents: new Set<string>(), machines: new Set<string>() };
    v.cost += u.cost;
    if (u.week_pct !== null) v.week = (v.week ?? 0) + u.week_pct;
    if (u.agent) v.agents.add(u.agent);
    if (u.node) v.machines.add(u.node);
    by.set(m, v);
  }
  const rows = [...by].sort((a, b) => (b[1].week ?? b[1].cost) - (a[1].week ?? a[1].cost));
  const top = Math.max(1, ...rows.map(([, v]) => v.week ?? v.cost));
  return (
    <div className="flex flex-col gap-2">
      {!s && <RowsLoading />}
      <div className="flex flex-col">
        {rows.map(([m, v]) => (
          <Ranked
            key={m}
            name={m}
            sub={`${v.agents.size} agents`}
            place={<MachinesOf ids={[...v.machines]} />}
            figures={spentText({ weekPct: v.week, cost: v.cost })}
            fill={(v.week ?? v.cost) / top}
          />
        ))}
      </div>
      <p className="text-xs text-muted">Each agent counts under the model it runs on now.</p>
    </div>
  );
}

export type CostRange = '7d' | '14d' | '30d';
export const COST_RANGES: readonly CostRange[] = ['7d', '14d', '30d'];

/** The daemon's name for cost whose folder no agent's worktree holds now. */
const UNMATCHED = '(unattributed)';
/** The stack's key for usage credits: paid on top of the plan, drawn above the day's plan money. */
const CREDITS = '(usage credits)';
const costName = (dir: Directory, a: string) =>
  a === UNMATCHED ? 'Removed or outside' : a === CREDITS ? 'Usage credits' : a ? nameOf(dir, a) : 'Your own sessions';
/** A day's cost with a temp's share under its agent, so an agent has one row, as in Agents. */
const byOwner = (dir: Directory, agents: Record<string, number>) => {
  const out: Record<string, number> = {};
  for (const [k, v] of Object.entries(agents)) {
    const o = k && k !== UNMATCHED ? ownerOf(dir, k) : k;
    out[o] = (out[o] ?? 0) + v;
  }
  return out;
};
/** A day's usage credits in dollars. */
const creditsOf = (d: object) => ('extra' in d ? (d.extra as Record<string, number>).USD : 0) ?? 0;

/** The unmatched cost's name, with what it is on hover. */
function Unmatched() {
  return (
    <span className="flex items-center gap-1">
      Removed or outside
      <HoverCard
        trigger={
          <button
            type="button"
            aria-label="What this is"
            className="grid size-5 place-items-center rounded-sm text-muted hover:bg-hover/30 hover:text-fg"
          >
            <Info size={13} />
          </button>
        }
      >
        <p className="w-56 p-2 text-sm">Removed agents, moved worktrees, or Claude used outside Handline.</p>
      </HoverCard>
    </span>
  );
}

/** The cost of each day stacked by agent, and under it each agent's total; agents in the chart colours. */
export function CostPerDay({ range }: { range: CostRange }) {
  const [hover, setHover] = useState<{ day: number; agent: string } | null>(null);
  const o = useOutlook(range).data;
  const dir = useDirectory();
  if (!o)
    return (
      <div className="flex flex-col gap-2">
        <div className="h-48 animate-pulse rounded-md bg-surface" />
        <RowsLoading rows={4} />
      </div>
    );
  // Plan money, from the daemon's plan reading; an older daemon's list prices otherwise.
  const days = (o.plan_cost_per_day ?? o.cost_per_day).map((d) => ({ ...d, agents: byOwner(dir, d.agents) }));
  const { agents, sums, all } = costByAgent({ ...o, cost_per_day: days });
  const order = agents.map((a, i) => ({ a, sum: sums[i] })).sort((x, y) => y.sum - x.sum);
  const tone = new Map(order.map((x, i) => [x.a, SERIES[i % SERIES.length]]));
  const plan = (d: (typeof days)[number]) => agents.reduce((n, a) => n + (d.agents[a] ?? 0), 0);
  const dayTotal = (d: (typeof days)[number]) => plan(d) + creditsOf(d);
  const credits = days.reduce((n, d) => n + creditsOf(d), 0);
  const of = (d: (typeof days)[number], a: string) => (a === CREDITS ? creditsOf(d) : (d.agents[a] ?? 0));
  const tones = (a: string) => (a === CREDITS ? 'bg-warning' : tone.get(a));
  // Usage credits sit on top of the plan stack, so they never read as part of it.
  const stack = credits > 0 ? [...order.map((x) => x.a), CREDITS] : order.map((x) => x.a);
  // Plan money per day is cents, so the scale has no dollar floor.
  const top = Math.max(0.01, ...days.map(dayTotal));
  return (
    <div className="flex flex-col gap-3">
      {/* Hovering a piece reads it beside the pointer: whose, how much, and the day's total; the other agents dim. */}
      <div
        className="relative flex h-48 items-end gap-1"
        role="img"
        aria-label="Cost per day, by agent"
        onMouseLeave={() => setHover(null)}
      >
        {days.map((d, i) => (
          <div key={d.day} className="flex h-full min-w-0 flex-1 flex-col justify-end gap-1">
            <div className="flex flex-col-reverse overflow-hidden rounded-sm" style={{ height: `${(dayTotal(d) / top) * 100}%` }}>
              {stack.map((a) => (
                <span
                  key={a}
                  onMouseEnter={() => setHover({ day: i, agent: a })}
                  className={`${tones(a)} transition-opacity ${hover && hover.agent !== a ? 'opacity-30' : ''}`}
                  style={{ flexGrow: of(d, a) }}
                />
              ))}
            </div>
            <span className="truncate text-center text-xs text-muted">{d.day.slice(5)}</span>
          </div>
        ))}
        {hover &&
          (() => {
            const d = days[hover.day];
            const at = ((hover.day + 0.5) / days.length) * 100;
            return (
              <div
                className="pointer-events-none absolute top-0 z-10 flex flex-col rounded-md border border-border bg-bg px-2 py-1 text-xs whitespace-nowrap shadow-popover"
                style={{ left: `${at}%`, transform: at > 70 ? 'translateX(calc(-100% - 8px))' : 'translateX(8px)' }}
              >
                <span className="flex items-center gap-1.5 text-fg">
                  <span className={`size-2 rounded-sm ${tones(hover.agent)}`} />
                  {costName(dir, hover.agent)} ${of(d, hover.agent).toFixed(2)}
                </span>
                <span className="text-muted">
                  {d.day} · ${dayTotal(d).toFixed(2)} that day
                </span>
              </div>
            );
          })()}
      </div>
      <div className="flex flex-col">
        {order.map(({ a, sum }) => (
          <Ranked
            key={a}
            name={a === UNMATCHED ? <Unmatched /> : costName(dir, a)}
            figures={`$${sum.toFixed(2)} · ${pct(sum, all)}%`}
            fill={sum / (order[0]?.sum || 1)}
            tone={tone.get(a)}
          />
        ))}
        {credits > 0 && (
          <Ranked
            name="Usage credits"
            sub="Paid on top of the plans"
            figures={`$${credits.toFixed(2)}`}
            fill={credits / (order[0]?.sum || credits)}
            tone="bg-warning"
          />
        )}
      </div>
    </div>
  );
}
