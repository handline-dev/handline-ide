import { Bar } from '#src/ui/Meter.tsx';
import { Unfold } from '#src/ui/Grow.tsx';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { MachinesOf, useMachines } from '#src/connection/PlaceWord.tsx';
import { pct } from '#src/format/count.ts';
// Under the Usage graph, one of four views at a time: the accounts, who used it (by agent), which models used it (each agent's use under
// the model it runs on now), and the cost per day stacked by agent. The figures are the daemon's (stats.get, stats.outlook).
import { nameOf, ownerOf, type Directory } from '@handline/app-core/shared';
import { effortWord, listedModel, modelWord } from '@handline/app-core/shared';
import { meteredAccounts } from '#src/usage/toolOutlook.ts';
import { costByAgent, planUsd, spentText, weekBudgets } from '@handline/app-core/usage';
import type { Stats } from '@handline/client';
import { useAgentOptions, useDirectory, useOutlook, useRead, useStats } from '@handline/app-data';
import { AccountName } from '#src/usage/AccountName.tsx';
import { Bot, ChartColumn, ChevronRight, Cpu, Info, KeyRound } from 'lucide-react';
import { HoverCard } from '#src/ui/HoverCard.tsx';
import { useState, type ReactNode } from 'react';
import { useKept } from '@handline/app-react';

/** The colours that tell agents apart in a stack (the chart series). */
const SERIES = ['bg-series-1', 'bg-series-2', 'bg-series-3', 'bg-series-4', 'bg-series-5', 'bg-series-6'];

export const VIEWS = ['accounts', 'agents', 'models', 'cost'] as const;
export type View = (typeof VIEWS)[number];
/** Each view's icon in the switch. */
export const VIEW_ICON: Record<View, ReactNode> = {
  accounts: <KeyRound size={12} />,
  agents: <Bot size={12} />,
  models: <Cpu size={12} />,
  cost: <ChartColumn size={12} />,
};
export const VIEW_WORD: Record<View, string> = { accounts: 'Accounts', agents: 'Agents', models: 'Models', cost: 'Cost per day' };

export type Win = Stats['window'];
export const WINDOWS: readonly Win[] = ['24h', '7d'];

/** A ranked list's rows while it loads, each the shape and height of a real row (Ranked): a name, its sub line when the rows have one,
 * a bar and the figures, pulsing. */
export function RowsLoading({ rows = 5, sub, place }: { rows?: number; sub?: boolean; place?: boolean }) {
  // The machines line (MachinesOf) shows only when there are several.
  const many = useMachines().many;
  return (
    <div className="flex flex-col" aria-busy="true" aria-label="Loading">
      {Array.from({ length: rows }, (_, i) => (
        <div key={i} className="flex animate-pulse items-center gap-4 border-b border-border py-2 text-sm">
          <div className="flex w-44 flex-col">
            <span className="flex h-5 items-center">
              <span className="h-3 w-24 rounded-sm bg-surface" />
            </span>
            {sub && (
              <span className="flex h-4 items-center">
                <span className="h-2.5 w-16 rounded-sm bg-surface" />
              </span>
            )}
            {place && many && (
              <span className="flex h-4 items-center">
                <span className="h-2.5 w-12 rounded-sm bg-surface" />
              </span>
            )}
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
  parts?: { key: string; name: ReactNode; figures: string }[];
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
        <div key={p.key} className="flex gap-4 pl-3 text-xs text-muted">
          <span className="min-w-0 flex-1 break-all">{p.name}</span>
          <span className="shrink-0 text-right tabular-nums">{p.figures}</span>
        </div>
      ))}
    </div>
  );
}

/** Calls of no agent: the founder's own sessions and the usage poll. */
const NO_AGENT = 'Your own sessions';
/** Calls of agents no list holds now. */
const GONE = 'Removed agents';

/** Where a use row counts: its agent (a temp's under its agent), or one of the two rows of no agent. */
const holderOf = (dir: Directory, agent: string) =>
  !agent ? NO_AGENT : dir.agents.length && !dir.agents.some((x) => x.key === agent) ? GONE : ownerOf(dir, agent);

/** The window's use rows, each priced in plan money: its week share of its account's weekly budget, not the calls' list price. */
function usePlanned(win: Win) {
  const s = useStats(win).data;
  const budgets = weekBudgets({ accounts: meteredAccounts(useOutlook('7d').data) });
  return { loaded: !!s, use: (s?.use ?? []).map((line) => ({ ...line, cost: planUsd(line.week_pct, budgets.get(line.account)) })) };
}
const dollars = (n: number) => `$${n.toFixed(2)}`;

type Use = { cost: number; week: number | null };
const add = (a: Use, b: { cost: number; week_pct: number | null }): Use => ({
  cost: a.cost + b.cost,
  week: b.week_pct === null ? a.week : (a.week ?? 0) + b.week_pct,
});
const size = (u: Use) => u.cost;

/** Who used it in the window, as a tree: each team (an agent and the agents named under it, `handline` and `handline.*`) with its total,
 * and under it each agent with its total and a row per account it ran on. A team opens and closes. */
export function ByAgent({ win }: { win: Win }) {
  const { loaded, use } = usePlanned(win);
  const [shut, setShut] = useKept<string[]>('shut', []);
  const keep = useKeepPlace(shut);
  const dir = useDirectory();
  type Agent = Use & { name: string; accounts: { account: string; use: Use }[]; machines: Set<string> };
  const agents = new Map<string, Agent>();
  for (const u of use) {
    // A temp's use counts under its agent, so the agent has one row, not one per session.
    const name = holderOf(dir, u.agent);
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
    const team = a.name === NO_AGENT || a.name === GONE ? a.name : workspaceOf(a.name);
    const t = teams.get(team) ?? { cost: 0, week: null, agents: [] };
    t.cost += a.cost;
    if (a.week !== null) t.week = (t.week ?? 0) + a.week;
    t.agents.push(a);
    teams.set(team, t);
  }
  // The use of no agent, and of removed ones, are plain rows at the end, not teams.
  const mine = teams.get(NO_AGENT);
  const gone = teams.get(GONE);
  teams.delete(NO_AGENT);
  teams.delete(GONE);
  const ordered = [...teams].sort((x, y) => size(y[1]) - size(x[1]));
  const top = Math.max(1e-9, ...[...teams.values(), mine, gone].map((t) => (t ? size(t) : 0)));
  // A row over several accounts is dollars alone; a week share only on an account's own line, of that account's week.
  const figures = (u: Use) => dollars(u.cost);
  const short = (key: string) => dir.agents.find((x) => x.key === key)?.name ?? nameOf(dir, key);
  return (
    <div className="flex flex-col gap-2">
      {!loaded && <RowsLoading />}
      {loaded && !use.length && <p className="text-sm text-muted">Nothing used yet</p>}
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
                        name={short(a.name) === team ? `${team} (itself)` : short(a.name)}
                        parts={a.accounts
                          .sort((x, y) => size(y.use) - size(x.use))
                          .map((c) => ({
                            key: c.account,
                            name: <AccountName name={c.account} />,
                            figures: spentText({ weekPct: c.use.week, cost: c.use.cost }),
                          }))}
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
      {gone && (
        <div className="pl-5">
          <Ranked name={GONE} figures={figures(gone)} fill={size(gone) / top} tone="bg-muted" />
        </div>
      )}
      {mine && (
        <div className="pl-5" title="Claude outside agents, and usage poll">
          <Ranked name={NO_AGENT} sub="No agent · usage poll" figures={figures(mine)} fill={size(mine) / top} tone="bg-muted" />
        </div>
      )}
    </div>
  );
}

/** Which models used it: each agent's use, a temp's included, under the model it runs on now (the daemon does not record a model per
 * call); agents gone and sessions outside any agent stand as what they are. */
export function ByModel({ win }: { win: Win }) {
  const { loaded, use } = usePlanned(win);
  const dir = useDirectory();
  // Seats too: a temp runs on its own model.
  const all = useRead('agents.list', {}).data?.agents ?? [];
  const models = useAgentOptions().data?.tool_models ?? [];
  const modelOf = new Map(
    all.map((a) => [
      a.key,
      [a.model && modelWord(a.model, listedModel(models, a.model)), a.effort && effortWord(a.effort)].filter(Boolean).join(' '),
    ]),
  );
  const by = new Map<string, { cost: number; agents: Set<string>; machines: Set<string> }>();
  for (const u of use) {
    const holder = holderOf(dir, u.agent);
    const own = holder === NO_AGENT || holder === GONE;
    const m = own ? holder : modelOf.get(u.agent) || modelOf.get(holder) || 'Model not set';
    const v = by.get(m) ?? { cost: 0, agents: new Set<string>(), machines: new Set<string>() };
    v.cost += u.cost;
    if (!own) v.agents.add(holder);
    if (u.node) v.machines.add(u.node);
    by.set(m, v);
  }
  const rows = [...by].sort((a, b) => b[1].cost - a[1].cost);
  const top = Math.max(1e-9, ...rows.map(([, v]) => v.cost));
  return (
    <div className="flex flex-col gap-2">
      {!loaded && <RowsLoading sub place />}
      <div className="flex flex-col">
        {rows.map(([m, v]) => (
          <Ranked
            key={m}
            name={m}
            sub={v.agents.size ? `${v.agents.size} ${v.agents.size === 1 ? 'agent' : 'agents'}` : undefined}
            place={<MachinesOf ids={[...v.machines]} />}
            figures={dollars(v.cost)}
            fill={v.cost / top}
          />
        ))}
      </div>
      <p className="text-xs text-muted">Counted under each agent's current model</p>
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
        <p className="w-56 p-2 text-sm">Removed agents, moved folders, outside Claude</p>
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
      <div className="flex flex-col gap-3">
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
