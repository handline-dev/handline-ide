// The fake daemon's usage numbers: stats.get and stats.outlook, made from the clock it is given.
import type { DaemonStatus, Outlook, Stats, Timestamp } from '@handline/contract';
import { badRequest } from '#src/errors.ts';
import { budget, planCostPerDay } from '#src/usage-budget.ts';
import { othersOf, rowsOf, type Seats } from '#src/usage-vendors.ts';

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
/** The plan money all accounts spend together in a week, at the pace of the last days, whatever their fees. */
const POOL_SPEND_USD = 33;
/** How long from now each account's week is guessed to run out before its reset: kappa, as its by_account says. */
const WEEK_RUNS_OUT: Record<string, number> = { kappa: 45 * HOUR };

/** When `account`'s week is guessed to run out before its reset, in ms, or null when it lasts (by_account week_runs_out_at). */
export function weekRunsOutAt(account: string, now: number): number | null {
  const ahead = WEEK_RUNS_OUT[account];
  return ahead === undefined ? null : now + ahead;
}
/** The daemon's guess is this many points over the week ahead. */
const GUESSES = 96;

/** A usage window: how long it is, when it resets next, the percent of it used per window so far and from now on, and when it last reset early. */
type Win = { period: number; reset: number; past: number; ahead: number; early?: number };

/** What a window has left at t: it empties at its pace and starts again whole at each reset. */
function leftAt(w: Win, t: number, now: number): number {
  const over = (start: number, at: number, pace: number) => (pace * (at - start)) / w.period;
  const began = (at: number) => w.reset - Math.ceil((w.reset - at) / w.period) * w.period;
  const start = (at: number) => Math.max(w.early !== undefined && w.early <= at ? w.early : 0, at >= w.reset ? w.reset : began(at));
  const used =
    t <= now
      ? over(start(t), t, w.past)
      : t < w.reset
        ? over(start(now), now, w.past) + over(now, t, w.ahead)
        : over(w.reset, w.reset + ((t - w.reset) % w.period), w.ahead);
  return Math.round(Math.min(100, Math.max(0, 100 - used)) * 100) / 100;
}

/** The window's resets in (from, to]. */
function resetsOf(w: Win, from: number, to: number): number[] {
  const out = w.early !== undefined && w.early > from ? [w.early] : [];
  const first = w.reset - Math.floor((w.reset - from) / w.period) * w.period;
  for (let t = first; t <= to; t += w.period) if (t > from) out.push(t);
  return out.sort((a, b) => a - b);
}

/** The window's trace from `from` to now, each reset a vertical rise, as the daemon draws it. */
function traceOf(w: Win, from: number, now: number): { at: Timestamp; left: number }[] {
  const at = (t: number) => new Date(t).toISOString();
  const resets = resetsOf(w, from, now);
  const steps = Array.from({ length: 49 }, (_, i) => from + ((now - from) * i) / 48).map((t) => ({ t, left: leftAt(w, t, now) }));
  const edges = resets.flatMap((t) => [
    { t, left: leftAt(w, t - 1, now) },
    { t, left: 100 },
  ]);
  return [...steps.filter((p) => !resets.includes(p.t)), ...edges].sort((a, b) => a.t - b.t).map((p) => ({ at: at(p.t), left: p.left }));
}

/** stats.outlook's by_account, each account's windows as its account row has them: alpha on pace in both, its week guessed to leave 12%
 * ($5.54 of an Ultra week) at its reset; beta's 5h window runs out in 25 minutes, before its reset an hour away, as its runway says;
 * kappa (the usage-stale seed's account with no 5h reading) an Ultra whose week reset early and runs out before its reset. */
function byAccount({ past, now, head }: { past: Outlook['past']; now: number; head: number }): Outlook['by_account'] {
  const iso = (t: number) => new Date(t).toISOString();
  const windows: Record<string, { five?: Win; week: Win }> = {
    alpha: {
      five: { period: FIVE, reset: now + 2.2 * HOUR, past: 73, ahead: 70 },
      week: { period: WEEK, reset: now + ALPHA_RESET, past: 106, ahead: 62 },
    },
    beta: {
      five: { period: FIVE, reset: now + HOUR, past: 110, ahead: 144 },
      week: { period: WEEK, reset: now + 100 * HOUR, past: 74, ahead: 74 },
    },
    kappa: { week: { period: WEEK, reset: now + 90 * HOUR, past: 224, ahead: 224, early: now - 30 * HOUR } },
  };
  const from = now - head;
  return Object.entries(windows).map(([account, { five, week }]) => {
    const runsOut = weekRunsOutAt(account, now);
    const point = (t: number) => ({
      at: iso(t),
      five_left: five ? leftAt(five, t, now) : null,
      week_left: leftAt(week, t, now),
    });
    const resets = [
      ...(five ? resetsOf(five, from, now + WEEK).map((t) => ({ at: iso(t), window: '5h' as const })) : []),
      ...resetsOf(week, from, now + WEEK).map((t) => ({ at: iso(t), window: '7d' as const })),
    ].sort((a, b) => Date.parse(a.at) - Date.parse(b.at));
    return {
      account,
      vendor: 'claude',
      past: past.map((p) => point(Date.parse(p.at))),
      future: Array.from({ length: GUESSES }, (_, i) => point(now + (WEEK * (i + 1)) / GUESSES)),
      five_trace: five ? traceOf(five, from, now) : [],
      week_trace: traceOf(week, from, now),
      resets,
      five_hour: !!five,
      forecast: account === 'alpha' ? { at: iso(now + ALPHA_RESET), unused_pct: 12, unused_usd: 5.54 } : null,
      five_runs_out_at: account === 'beta' ? iso(now + BETA_RUNS_OUT_S * 1000) : null,
      week_runs_out_at: runsOut === null ? null : iso(runsOut),
    };
  });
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

/** The accounts' week left together at t: they spend POOL_SPEND_USD a week, from alpha first as its week resets first, so at its reset
 *  its whole week comes back. */
function poolGuess(now: number, plan: ReturnType<typeof budget>): (t: number) => number {
  const end = plan.left_pct ?? 50;
  const rate = plan.week_usd > 0 ? (POOL_SPEND_USD / plan.week_usd) * 100 : 0;
  const alpha = plan.accounts.find((a) => a.account === 'alpha');
  const refill = alpha && plan.week_usd > 0 ? (alpha.week_usd / plan.week_usd) * 100 : 0;
  const reset = now + ALPHA_RESET;
  const atReset = Math.max(0, end - (rate * ALPHA_RESET) / WEEK);
  return (t) =>
    t < reset ? Math.max(0, end - (rate * (t - now)) / WEEK) : Math.max(0, Math.min(100, atReset + refill) - (rate * (t - reset)) / WEEK);
}

/** The guess a week ahead whatever the range, as the daemon's goes. */
function futureOf(now: number, guess: (t: number) => number): { at: Timestamp; left_pct: number }[] {
  return Array.from({ length: 24 }, (_, i) => {
    const t = now + (WEEK * (i + 1)) / 24;
    return { at: new Date(t).toISOString(), left_pct: Math.round(guess(t) * 100) / 100 };
  });
}

/** daemon.status weeks and week_left_pct: each tool's week left, and whether its guess reaches nothing left within the week, as
 *  stats.outlook's by_vendor, and the total's. */
export function weeksOf(o: { nowIso: Timestamp } & Seats): { weeks: NonNullable<DaemonStatus['weeks']>; left: number | null } {
  const { by_vendor = [], budget: all } = outlookOf({ ...o, range: '7d' });
  const weeks = by_vendor.map((v) => ({
    vendor: v.vendor,
    left_pct: v.budget.left_pct,
    short: v.future.some((p) => p.left_pct !== null && p.left_pct <= 0),
  }));
  return { weeks, left: all?.left_pct ?? null };
}

export function outlookOf({
  nowIso,
  range,
  pick,
  fees,
  others = [],
  only,
  justReset = false,
}: {
  nowIso: Timestamp;
  range: Outlook['range'];
  pick?: unknown;
  /** alpha's week reset an hour ago: its week is whole, so its guess is the whole week unused at its next reset. */
  justReset?: boolean;
} & Seats): Outlook {
  if (!['12h', '24h', '3d', '7d', '14d', '30d'].includes(range)) throw badRequest(`no range ${range}`, 'range');
  const now = Date.parse(nowIso);
  const span = SPANS[range];
  const head = Math.min(span, 14 * DAY);
  const steps = 12;
  const step = Math.max(15 * 60_000, (head * 2) / 96);
  const at = (t: number) => new Date(t).toISOString();
  const claude = budget(fees, { only, readAt: at(now - 20_000) });
  const plan = budget(fees, { only, readAt: at(now - 20_000), more: rowsOf(others, now) });
  // The week line weighs each account by its budget, as the title does, so at now it is the budget's left.
  const end = plan.left_pct ?? 50;
  const pastTo = (left: number) =>
    Array.from({ length: steps + 1 }, (_, i) => ({ at: at(now - head + (head * i) / steps), left_pct: 90 - (i * (90 - left)) / steps }));
  const past = pastTo(end);
  const claudePast = pastTo(claude.left_pct ?? 50);
  const beside = othersOf(others, { now, from: now - head, times: past.map((p) => Date.parse(p.at)), fees });
  const seeded = byAccount({
    // An account's history at the daemon's step (its OutlookPoints, 96 over twice the range, never under 15 minutes): 30 minutes for 24h.
    past: Array.from({ length: Math.floor(head / step) + 1 }, (_, i) => {
      const t = now - head + i * step;
      return { at: at(t), left_pct: 90 - ((90 - end) * (t - (now - head))) / head };
    }),
    now,
    head,
  });
  const claudeFuture = futureOf(now, poolGuess(now, claude));
  // Each tool's own guess, weighed together: the others' has four points to one of these.
  const parts = [
    { usd: claude.week_usd, left: (i: number) => claudeFuture[i].left_pct },
    ...beside.vendors
      .filter((v) => v.future.length)
      .map((v) => ({ usd: v.budget.week_usd, left: (i: number) => v.future[4 * i + 3].left_pct ?? 0 })),
  ];
  const all = parts.reduce((n, p) => n + p.usd, 0);
  const future = claudeFuture.map((p, i) => ({
    ...p,
    left_pct: all > 0 ? parts.reduce((n, x) => n + x.usd * x.left(i), 0) / all : p.left_pct,
  }));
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
    by_vendor: [
      ...(only?.length === 0
        ? []
        : [
            {
              vendor: 'claude',
              past: claude.accounts.length ? claudePast : [],
              future: claude.accounts.length ? claudeFuture : [],
              trace: claude.accounts.length ? claudePast.map((p) => ({ at: p.at, left: p.left_pct })) : [],
              readings: [],
              read_at: claude.accounts.length ? at(now - 20_000) : null,
              budget: claude,
            },
          ]),
      ...beside.vendors,
    ],
    by_account: [
      ...(seeded ?? [])
        .filter((a) => !only || only.includes(a.account))
        .map((a) => (justReset && a.account === 'alpha' ? resetNow(a, now) : a)),
      ...beside.accounts,
    ],
    ...(pick !== undefined && {
      overlay: (Object.hasOwn(OVERLAYS, pick) ? OVERLAYS[pick] : []).map((v, i) => (i < past.length ? v : 0)).slice(0, past.length),
    }),
  };
}
