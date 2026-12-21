// stats.outlook's accounts of the tools beside Claude: read from the daemon's own account rows, so an account added is in it. A Codex
// account's figure moves only with a turn, so its line is steps with a reading at each.
import type { Account, Outlook, Timestamp, VendorOutlook } from '@handline/contract';
import { budget, type BudgetRow, type Fees } from '#src/usage-budget.ts';

const HOUR = 3_600_000;
const DAY = 24 * HOUR;
const WEEK = 7 * DAY;
const FEES: Record<string, number> = { Plus: 20, 'Pro 100': 100, 'Pro 200': 200 };
/** Points of its week a Codex account uses a day from now on. */
const PACE = 6;
type ByAccount = NonNullable<Outlook['by_account']>[number];

/** What of the daemon's accounts the outlook reads: their fees, the ones of other tools than Claude, and the Claude ones to keep (all the
 *  seeded ones when absent). */
export type Seats = { fees?: Fees; others?: Account[]; only?: string[] };

export function seatsOf(d: { list(): { accounts: Account[] }; planFee: Fees; listedOnly: boolean }): Seats {
  const all = d.list().accounts;
  const claude = all.filter((a) => a.vendor === 'claude').map((a) => a.name);
  return {
    fees: (name) => d.planFee(name),
    others: all.filter((a) => a.vendor !== 'claude'),
    ...((d.listedOnly || claude.length === 0) && { only: claude }),
  };
}

const iso = (t: number): Timestamp => new Date(t).toISOString();
const readAt = (a: Account, now: number): number | null => (a.weekly ? now - (a.age_s ?? 0) * 1000 : null);

/** The accounts' budget rows; none for a tool that reports no usage. */
export const rowsOf = (accounts: Account[], now: number): BudgetRow[] =>
  accounts
    .filter((a) => a.vendor === 'codex')
    .map((a) => {
      const at = readAt(a, now);
      const plan = a.plan ?? null;
      return { account: a.name, plan, fee: FEES[plan ?? ''] ?? 0, used: a.weekly?.used_pct ?? null, readAt: at === null ? null : iso(at) };
    });

/** A read Codex account's by_account row: level between its turns, then PACE points a day, whole again at its reset. */
function accountOf(a: Account, last: number, o: { now: number; from: number; times: number[]; weekUsd: number }) {
  const { now, from, times, weekUsd } = o;
  const weekly = a.weekly!;
  // The last turn is at its reading, with four more 7 hours apart, each using a fifth of the total.
  const turns = Array.from({ length: 5 }, (_, i) => ({ t: last - (4 - i) * 7 * HOUR, left: 100 - (weekly.used_pct * (i + 1)) / 5 }));
  const reset = weekly.resets_at ? Date.parse(weekly.resets_at) : now + WEEK;
  const at = (t: number) => turns.filter((x) => x.t <= t).at(-1)?.left ?? 100;
  const ahead = (t: number) => (t < reset ? Math.max(0, at(now) - (PACE * (t - now)) / DAY) : 100 - (PACE * (t - reset)) / DAY);
  const unused = ahead(reset - 1);
  const steps = turns
    .filter((x) => x.t > from)
    .flatMap((x) => [
      { at: iso(x.t), left: at(x.t - 1) },
      { at: iso(x.t), left: x.left },
    ]);
  const row = {
    account: a.name,
    vendor: a.vendor,
    past: times.map((t) => ({ at: iso(t), five_left: null, week_left: at(t) })),
    future: Array.from({ length: 96 }, (_, i) => now + (WEEK * (i + 1)) / 96).map((t) => ({
      at: iso(t),
      five_left: null,
      week_left: ahead(t),
    })),
    resets: [{ at: iso(reset), window: '7d' }],
    five_hour: false,
    forecast: { at: iso(reset), unused_pct: unused, unused_usd: Math.round(unused * weekUsd) / 100 },
    five_runs_out_at: null,
    week_runs_out_at: null,
    five_trace: [],
    week_trace: [{ at: iso(from), left: at(from) }, ...steps, { at: iso(now), left: at(now) }],
  } satisfies ByAccount;
  return { row, turns, last, at, weekUsd };
}

/** by_vendor's rows of the tools beside Claude, by name, and by_account's rows of their read accounts. */
export function othersOf(
  accounts: Account[],
  o: { now: number; from: number; times: number[]; fees?: Fees },
): { vendors: VendorOutlook[]; accounts: ByAccount[] } {
  const rows: ByAccount[] = [];
  const vendors = [...new Set(accounts.map((a) => a.vendor))].sort().map((vendor): VendorOutlook => {
    const own = accounts.filter((a) => a.vendor === vendor);
    const plan = budget(o.fees, { only: [], more: rowsOf(own, o.now) });
    const read = own.flatMap((a) => {
      const money = plan.accounts.find((line) => line.account === a.name);
      const last = readAt(a, o.now);
      return money && last !== null ? [accountOf(a, last, { ...o, weekUsd: money.week_usd })] : [];
    });
    rows.push(...read.map((a) => a.row));

    // Live weighs the accounts by their week budgets, or equally when none has a budget.
    const hasBudget = plan.accounts.some((a) => a.week_usd > 0);
    const weighted = read.map((a) => ({ ...a, weight: hasBudget ? a.weekUsd : 1 })).filter((a) => a.weight > 0);
    const total = weighted.reduce((sum, a) => sum + a.weight, 0);
    const read_at = read.length ? iso(Math.max(...read.map((a) => a.last))) : null;
    if (!total) return { vendor, past: [], future: [], trace: [], readings: [], read_at, budget: plan };
    const mean = (left: (account: (typeof weighted)[number]) => number) =>
      Math.round((weighted.reduce((sum, a) => sum + a.weight * left(a), 0) / total) * 100) / 100;
    const pointAt = (t: number) => ({ at: iso(t), left: mean((a) => a.at(t)) });
    const turns = [...new Set(weighted.flatMap((a) => a.turns.map((turn) => turn.t)))].sort((a, b) => a - b);
    const trace = turns
      .filter((t) => t > o.from)
      .flatMap((t) => {
        const after = pointAt(t);
        const before = mean((a) => a.at(t - 1));
        return before === after.left ? [after] : [{ at: after.at, left: before }, after];
      });
    const series = (key: 'past' | 'future') =>
      weighted[0].row[key].map(({ at }, i) => ({ at, left_pct: mean((a) => a.row[key][i].week_left) }));
    return {
      vendor,
      past: series('past'),
      future: series('future'),
      trace: [pointAt(o.from), ...trace, pointAt(o.now)],
      readings: turns.filter((t) => t >= o.from).map(pointAt),
      read_at,
      budget: plan,
    };
  });
  return { vendors, accounts: rows };
}
