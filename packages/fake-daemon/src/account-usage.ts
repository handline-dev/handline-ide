// accounts.list's usage fields: a row has them only when the caller asked with `usage: true`.
import type { Account } from '@handline/contract';
import { invalidParams } from '#src/errors.ts';

const window = (name: string, minutes: number, w: Account['five_hour']) => ({
  window: name,
  minutes,
  pct: w ? Math.round(w.used_pct) : null,
  effective: w ? Math.round(w.used_pct) : null,
  source: w?.source ?? 'none',
  reset: w?.resets_at ?? null,
});

/** `rows` as accounts.list answers them for `p`: without usage, none of the usage fields; with it, the windows, runway and the rest. */
export function usageRows(rows: Account[], p: Record<string, unknown>): Account[] {
  if (p.usage !== undefined && typeof p.usage !== 'boolean') throw invalidParams('usage is true or false', 'usage');
  return rows.map((a) => {
    const { plan, assignable, assign_reason, not_picked, pace, ...row } = a;
    if (p.usage !== true) return row;
    const read = a.five_hour ?? a.weekly;
    const walled = (a.five_hour?.used_pct ?? 0) >= 100 || (a.weekly?.used_pct ?? 0) >= 100;
    return {
      ...row,
      plan: plan ?? null,
      pace: pace ?? null,
      assignable: assignable ?? a.login_state === 'ok',
      assign_reason: assign_reason ?? '',
      not_picked: not_picked ?? null,
      windows: [window('5h', 300, a.five_hour), window('7d', 10080, a.weekly)],
      ctx_pct: null,
      age_s: read ? 0 : null,
      runway: walled ? 'at the wall' : read ? 'lasts the window' : 'unknown',
    } as unknown as Account;
  });
}
