// The fake daemon's usage numbers: stats.get and stats.outlook, made from the clock it is given.
import type { Outlook, Stats, Timestamp } from '@handline/contract';
import { badRequest } from '#src/errors.ts';
import { budget, planCostPerDay, type Fees } from '#src/usage-budget.ts';

export const HOUR = 3_600_000;
export const DAY = 24 * HOUR;
export const AGENTS = ['handline.architect', 'handline.auditor', 'handline.term-build'];
/** The fake's own machine (node.status) and a runner some calls were spent on. */
export const SELF_NODE = 'm-fake';
export const RUNNER_NODE = 'n-d-studio'; // the devices seed's lent Studio, so node.status names it

/** What the outlook_agent_use fixtures name (--var outlook_agent=grp.one): two agents, grp.one on two machines. */
const AGENT_USE = [
  { agent: 'grp.one', node: SELF_NODE, tokens: 6000, cost: 2.5, share: 0.5, fracs: { alpha: 0.5 } },
  { agent: 'grp.one', node: RUNNER_NODE, tokens: 3000, cost: 1, share: 0.2, fracs: { alpha: 0.2 } },
  { agent: 'grp.two', node: SELF_NODE, tokens: 3000, cost: 1.5, share: 0.3, fracs: { alpha: 0.3 } },
].sort((a, b) => b.cost - a.cost);
const OVERLAYS: Record<string, number[]> = {
  'grp.one': [0, 1.5, 2.9, 4, 5, 5.5, 6, 6.2, 6.4, 6.6, 6.8, 7, 7.2],
  'grp.two': [0, 0.5, 1.2, 1.5, 1.8, 2, 2.1, 2.2, 2.3, 2.4, 2.5, 2.6, 2.7],
};

const FIVE = 5 * HOUR;
/** How long beta's 5h window lasts at its pace: less than the hour to its reset, so a page shows when its agents stop. */
const BETA_RUNS_OUT_S = 25 * 60;
const WEEK = 7 * DAY;
const ALPHA_RESET = 70 * HOUR;

/** What an account's 5h window had left at t: it fills from `low` toward `high` used through each 5h window, so a graph shows the sawtooth the real samples make. */
function fiveLeft(t: number, low: number, high: number): number {
  const phase = (((t % FIVE) + FIVE) % FIVE) / FIVE;
  return Math.round((100 - (low + (high - low) * phase)) * 100) / 100;
}

/** The 5h resets in (from, to], at the boundaries fiveLeft refills on. */
function fiveResets(from: number, to: number): { at: Timestamp; window: '5h' }[] {
  const out: { at: Timestamp; window: '5h' }[] = [];
  for (let t = Math.floor(from / FIVE) * FIVE + FIVE; t <= to; t += FIVE) out.push({ at: new Date(t).toISOString(), window: '5h' });
  return out;
}

/** A 5h window's trace from `from` to `to`: its sawtooth, each refill a vertical drop at the boundary, as the daemon draws a reset. */
function fiveTrace({ from, to, low, high }: { from: number; to: number; low: number; high: number }): { at: Timestamp; left: number }[] {
  const out = [{ at: new Date(from).toISOString(), left: fiveLeft(from, low, high) }];
  for (let t = Math.floor(from / FIVE) * FIVE + FIVE; t <= to; t += FIVE)
    out.push({ at: new Date(t).toISOString(), left: 100 - high }, { at: new Date(t).toISOString(), left: 100 - low });
  out.push({ at: new Date(to).toISOString(), left: fiveLeft(to, low, high) });
  return out;
}

/** stats.outlook's by_account: alpha a little above the average, beta below it, so the two average to about `left_pct`; alpha's week resets as its account row says. Each past point also has its 5h left (alpha works harder than beta) and the 5h resets of the past are listed, so an account's history graph draws both windows. The fake does not pace, so there is no line, and it guesses no 5h future. alpha's week is guessed to leave 12% ($5.54 of an Ultra week) at its reset; beta's 5h window runs out in 25 minutes, before the reset an hour away that its account row carries, as its runway says, and its week reset is not known. kappa (the usage-stale seed's account with no 5h reading) is an Ultra: its week and no 5h window. */
function byAccount({
  past,
  future,
  now,
  head,
}: {
  past: Outlook['past'];
  future: Outlook['future'];
  now: number;
  head: number;
}): Outlook['by_account'] {
  const points = (pts: Outlook['past'], d: number, five?: [number, number]) =>
    pts.map((p) => ({
      at: p.at,
      five_left: five ? fiveLeft(Date.parse(p.at), ...five) : null,
      week_left: p.left_pct === null ? null : Math.min(100, Math.max(0, p.left_pct + d)),
      line_left: null,
    }));
  const reset = now + ALPHA_RESET; // the same reset alpha's account row carries
  const week = (pts: ReturnType<typeof points>) => pts.map((p) => ({ at: p.at, left: p.week_left }));
  const from = past.length ? Date.parse(past[0].at) : now;
  const byTime = (a: { at: Timestamp }, b: { at: Timestamp }) => Date.parse(a.at) - Date.parse(b.at);
  return [
    {
      account: 'alpha',
      past: points(past, 5, [10, 80]),
      five_trace: fiveTrace({ from, to: now, low: 10, high: 80 }),
      week_trace: week(points(past, 5)),
      future: points(future, 5),
      five_hour: true,
      forecast: { at: new Date(reset).toISOString(), unused_pct: 12, unused_usd: 5.54 },
      five_runs_out_at: null,
      week_runs_out_at: null,
      resets: [
        ...fiveResets(now - head, now),
        { at: new Date(now - head / 2).toISOString(), window: '7d' as const },
        { at: new Date(reset).toISOString(), window: '7d' as const },
      ].sort(byTime),
    },
    {
      account: 'beta',
      past: points(past, -5, [0, 35]),
      five_trace: fiveTrace({ from, to: now, low: 0, high: 35 }),
      week_trace: week(points(past, -5)),
      future: points(future, -5),
      resets: fiveResets(now - head, now),
      five_hour: true,
      forecast: null,
      five_runs_out_at: new Date(now + BETA_RUNS_OUT_S * 1000).toISOString(),
      week_runs_out_at: null,
    },
    {
      account: 'kappa',
      past: points(past, 0),
      five_trace: [],
      week_trace: week(points(past, 0)),
      future: points(future, 0),
      resets: [],
      five_hour: false,
      forecast: null,
      five_runs_out_at: null,
      week_runs_out_at: null,
    },
  ];
}
type ByAccount = NonNullable<Outlook['by_account']>[number];
/** An account whose week reset an hour ago: a reset then, its week whole from it on, and the next a week later, guessed wholly unused. */
function resetNow(a: ByAccount, now: number): ByAccount {
  const was = now - HOUR;
  const next = new Date(was + WEEK).toISOString();
  const whole = <P extends { at: Timestamp; week_left: number | null }>(p: P): P =>
    Date.parse(p.at) >= was ? { ...p, week_left: 100 } : p;
  return {
    ...a,
    past: a.past.map(whole),
    future: a.future.map(whole),
    week_trace: a.week_trace.map((p) => (Date.parse(p.at) >= was ? { ...p, left: 100 } : p)),
    forecast: { at: next, unused_pct: 100, unused_usd: 46.15 },
    resets: [
      ...a.resets.filter((r) => r.window === '5h'),
      { at: new Date(was).toISOString(), window: '7d' as const },
      { at: next, window: '7d' as const },
    ].sort((x, y) => Date.parse(x.at) - Date.parse(y.at)),
  };
}

/** [agent, machine, account, tokens, list-price cost]: the architect and auditor share alpha with the founder's own sessions (agent ''), the auditor also used beta, which the architect moved to, from the runner as well as here. */
const CALLS: [string, string, string, number, number][] = [
  [AGENTS[0], SELF_NODE, 'alpha', 9_200_000, 18],
  [AGENTS[1], SELF_NODE, 'alpha', 3_100_000, 6],
  ['', SELF_NODE, 'alpha', 3_000_000, 6],
  [AGENTS[0], SELF_NODE, 'beta', 1_000_000, 2],
  [AGENTS[1], SELF_NODE, 'beta', 900_000, 1.8],
  [AGENTS[1], RUNNER_NODE, 'beta', 600_000, 1.2],
  [AGENTS[2], SELF_NODE, 'gamma', 400_000, 1],
];
/** The live board's shape on top (the usage-real seed): the seats-busy temps' use on both accounts, and a removed agent's. */
const REAL_CALLS: [string, string, string, number, number][] = [
  ['a5', SELF_NODE, 'alpha', 4_000_000, 8], // local-ref-ok, a fake seat's key
  ['a5', SELF_NODE, 'beta', 1_500_000, 3], // local-ref-ok
  ['a6', RUNNER_NODE, 'beta', 2_000_000, 4], // local-ref-ok
  ['a99', SELF_NODE, 'alpha', 500_000, 1], // local-ref-ok, an agent no list holds
];
/** Points each account's week rose in the window; gamma has no reading. */
const RISE: Record<string, { '24h': number; '7d': number }> = { alpha: { '24h': 8, '7d': 30 }, beta: { '24h': 3, '7d': 10 } };

/** Each row's week_pct is its share of the account's cost times the account's rise, so an account's rows add up to its rise. */
function useOf(week: boolean, real: boolean): Stats['use'] {
  const scale = week ? 1 : 0.25;
  const calls = real ? [...CALLS, ...REAL_CALLS] : CALLS;
  const cost = new Map<string, number>();
  for (const [, , account, , c] of calls) cost.set(account, (cost.get(account) ?? 0) + c);
  return calls
    .map(([agent, node, account, tokens, c]) => {
      const share = c / cost.get(account)!;
      const rise = RISE[account]?.[week ? '7d' : '24h'];
      return {
        agent,
        account,
        node,
        tokens: Math.round(tokens * scale),
        cost: Math.round(c * scale * 100) / 100,
        share: Math.round(share * 10_000) / 10_000,
        week_pct: rise === undefined ? null : Math.round(share * rise * 100) / 100,
      };
    })
    .sort((a, b) => b.cost - a.cost);
}

export function statsOf(nowIso: Timestamp, window: '24h' | '7d', { real = false } = {}): Stats {
  const until = Date.parse(nowIso);
  const week = window === '7d';
  return {
    window,
    since: new Date(until - (week ? 7 * DAY : DAY)).toISOString(),
    until: new Date(until).toISOString(),
    tasks_done: week ? 19 : 3,
    your_wait_s: week ? 1080 : 600,
    use: useOf(week, real),
    moves: week ? 6 : 1,
    handoffs: week ? 9 : 2,
    blocks: week ? 4 : 0,
    per_account: [
      { account: 'alpha', five_hour_used_pct: 41, weekly_used_pct: 62 },
      { account: 'beta', five_hour_used_pct: 88, weekly_used_pct: 30 },
      { account: 'gamma', five_hour_used_pct: null, weekly_used_pct: null },
    ],
  };
}

const SPANS = { '12h': 12 * HOUR, '24h': DAY, '3d': 3 * DAY, '7d': 7 * DAY, '14d': 14 * DAY, '30d': 30 * DAY };

/** The outlook's cost_per_day: one row per day of the range. */
function costPerDay(nowIso: Timestamp, range: Outlook['range']): Outlook['cost_per_day'] {
  const now = Date.parse(nowIso);
  const span = SPANS[range];
  const days = Math.max(1, Math.min(30, Math.round(span / DAY)));
  return Array.from({ length: days }, (_, i) => ({
    day: new Date(now - (days - 1 - i) * DAY).toISOString().slice(0, 10),
    agents: { [AGENTS[0]]: 4 + (i % 3), [AGENTS[1]]: 1 + (i % 2), [AGENTS[2]]: i % 4 === 0 ? 0 : 2 },
  }));
}

export function outlookOf({
  nowIso,
  range,
  pick,
  fees,
  justReset = false,
}: {
  nowIso: Timestamp;
  range: Outlook['range'];
  pick?: unknown;
  fees?: Fees;
  /** alpha's week reset an hour ago: its week is whole, so its guess is the whole week unused at its next reset. */
  justReset?: boolean;
}): Outlook {
  if (!['12h', '24h', '3d', '7d', '14d', '30d'].includes(range)) throw badRequest(`no range ${range}`, 'range');
  const now = Date.parse(nowIso);
  const span = SPANS[range];
  const head = Math.min(span, 14 * DAY);
  const steps = 12;
  const step = Math.max(15 * 60_000, (head * 2) / 96);
  const at = (t: number) => new Date(t).toISOString();
  const plan = budget(fees);
  // The week line weighs each account by its budget, as the title does, so at now it is the budget's left.
  const end = plan.left_pct ?? 50;
  const past = Array.from({ length: steps + 1 }, (_, i) => ({
    at: at(now - head + (head * i) / steps),
    left_pct: 90 - (i * (90 - end)) / steps,
  }));
  // The guess goes a week ahead whatever the range, as the daemon's does, and refills at alpha's reset.
  const guess = (t: number) => {
    const paced = Math.max(0, end - ((t - now) / WEEK) * end);
    return t >= now + ALPHA_RESET ? Math.min(100, paced + (100 - paced) / 3) : paced;
  };
  const future = Array.from({ length: 24 }, (_, i) => {
    const t = now + (WEEK * (i + 1)) / 24;
    return { at: at(t), left_pct: guess(t) };
  });
  if (pick !== undefined && typeof pick !== 'string') throw badRequest('agent is a string', 'agent');
  const cost_per_day = costPerDay(nowIso, range);
  return {
    range,
    now: at(now),
    accounts: 2,
    past,
    future,
    trace: past.map((p) => ({ at: p.at, left: p.left_pct })),
    runway: [
      { account: 'alpha', runs_out_in_seconds: null, week_resets_at: at(now + ALPHA_RESET) },
      { account: 'beta', runs_out_in_seconds: BETA_RUNS_OUT_S, week_resets_at: null },
    ],
    cost_per_day,
    plan_cost_per_day: planCostPerDay(cost_per_day),
    budget: plan,
    agent_use: AGENT_USE.map((u) => ({ ...u, fracs: { ...u.fracs } })),
    // An account's history at the daemon's step (its OutlookPoints, 96 over twice the range, never under 15 minutes): 30 minutes for 24h.
    by_account: byAccount({
      past: Array.from({ length: Math.floor(head / step) + 1 }, (_, i) => {
        const t = now - head + i * step;
        return { at: at(t), left_pct: 90 - ((90 - end) * (t - (now - head))) / head };
      }),
      future,
      now,
      head,
    })?.map((a) => (justReset && a.account === 'alpha' ? resetNow(a, now) : a)),
    ...(pick !== undefined && {
      overlay: (Object.hasOwn(OVERLAYS, pick) ? OVERLAYS[pick] : []).map((v, i) => (i < past.length ? v : 0)).slice(0, past.length),
    }),
  };
}
