// Usage in plan money: each account's weekly budget is its monthly fee x 12 / 52, and what is used of it is its week percent of that. Pure.
import type { Outlook } from '@handline/client';

type Budget = NonNullable<Outlook['budget']>;

const usd = (n: number) => `$${n.toFixed(2)}`;

/** The top line's money: "$31.20 of $46.15 left this week"; null with no account that counts. */
export function budgetLeftWords(b: { week_usd: number; left_usd: number | null } | null | undefined): string | null {
  if (!b || !(b.week_usd > 0) || b.left_usd === null) return null;
  return `${usd(b.left_usd)} of ${usd(b.week_usd)} left this week`;
}

/** The weekly budget of each account, by name, for turning a week percent into plan money. */
export const weekBudgets = (b: Pick<Budget, 'accounts'> | null | undefined): Map<string, number> =>
  new Map((b?.accounts ?? []).map((a) => [a.account, a.week_usd]));

/** An agent's plan money on an account: its share of the week times the account's weekly budget; 0 with no share or no budget. */
export const planUsd = (weekPct: number | null, weekUsd: number | undefined): number =>
  weekPct === null || !weekUsd ? 0 : (weekPct / 100) * weekUsd;

type Extra = NonNullable<Budget['accounts'][number]['extra']>;

/** An amount in its currency: "$12.40" for dollars, "12.40 EUR" otherwise. */
const money = (n: number, currency: string | null) => (!currency || currency === 'USD' ? usd(n) : `${n.toFixed(2)} ${currency}`);

/** The top line's usage credits: "+$12.40 spent on usage credits this month"; null when nothing was spent. */
export function creditsMonthWords(spent: Record<string, number> | null | undefined): string | null {
  const parts = Object.entries(spent ?? {})
    .filter(([, n]) => n > 0)
    .map(([c, n]) => `+${money(n, c)}`);
  return parts.length ? `${parts.join(' ')} spent on usage credits this month` : null;
}

/** An account's usage credits under its Week bar, the amount first so a narrow column wraps after it: "Usage credits $12.40 of $50.00
 *  this month"; null when they are off or unknown. `spent` is true when it spent some this month. */
export function creditsLine(x: Extra | null | undefined): { text: string; spent: boolean } | null {
  if (!x?.on) return null;
  const spent = x.spent ?? 0;
  const of = x.cap === null ? 'this month, no limit' : `of ${money(x.cap, x.currency)} this month`;
  return { text: `Usage credits ${money(spent, x.currency)} ${of}`, spent: spent > 0 };
}

/** What pays once the week runs out, from the accounts' usage credits: "Then usage credits pay · $35.50 of $50.00 left this month", or
 *  "Then usage credits pay, no limit"; null when no account has credits on with some left. */
export function creditsThenWords(extras: readonly (Extra | null | undefined)[]): string | null {
  const on = extras.filter((x): x is Extra => !!x?.on && (x.cap === null || x.cap > (x.spent ?? 0)));
  if (!on.length) return null;
  if (on.some((x) => x.cap === null)) return 'Then usage credits pay, no limit';
  const currency = on[0].currency;
  const same = on.filter((x) => x.currency === currency);
  const cap = same.reduce((n, x) => n + (x.cap ?? 0), 0);
  const left = same.reduce((n, x) => n + (x.cap ?? 0) - (x.spent ?? 0), 0);
  return `Then usage credits pay · ${money(left, currency)} of ${money(cap, currency)} left this month`;
}
