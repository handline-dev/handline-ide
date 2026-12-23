// What a task cost (task.get's spend), in the words a task page shows. Pure.
import type { TaskDetail } from '@handline/client';
import { spentText } from '#src/stats.ts';

export type TaskSpend = NonNullable<TaskDetail['spend']>;

/** Dollars as "$4.20"; an amount that rounds to no cent is "under $0.01", never a zero that reads as free. */
export const usdText = (usd: number): string => (usd > 0 && usd < 0.005 ? 'under $0.01' : spentText({ weekPct: null, cost: usd }));

type Unpriced = TaskSpend['unpriced_tokens'];

/** A token count as "1.2M", "340k" or the plain number. */
export const tokenText = (n: number): string =>
  n >= 999_500 ? `${Math.round(n / 100_000) / 10}M` : n >= 1000 ? `${Math.round(n / 1000)}k` : String(n);

/** The tokens of every kind a task used at a price nobody knows. */
export const unpricedTotal = (u: Unpriced): number => u.input + u.output + u.cache_read + u.cache_write;

/** The one line by a task's clock. The calls are priced at list price, which a subscription does not pay, so the line says whose price it is;
 *  tokens at no known price are named beside the dollars, never counted into them, and never shown as a zero. */
export function taskCostText(s: Pick<TaskSpend, 'usd'> & { unpriced_tokens?: Unpriced }): string {
  const unknown = s.unpriced_tokens ? unpricedTotal(s.unpriced_tokens) : 0;
  const unpriced = `${tokenText(unknown)} tokens at unknown price`;
  if (!(s.usd > 0)) return unknown > 0 ? unpriced : `${usdText(s.usd)} at list prices`;
  return unknown > 0 ? `${usdText(s.usd)} at list prices · includes ${unpriced}` : `${usdText(s.usd)} at list prices`;
}

/** One side of the breakdown (by agent, or by model), largest first and by name among equals: each key's dollars and its share of the whole. */
export function spendShares(by: Record<string, number>): { key: string; usd: number; share: number }[] {
  const all = Object.values(by).reduce((sum, usd) => sum + usd, 0);
  return Object.entries(by)
    .map(([key, usd]) => ({ key, usd, share: all > 0 ? usd / all : 0 }))
    .sort((a, b) => b.usd - a.usd || a.key.localeCompare(b.key));
}
