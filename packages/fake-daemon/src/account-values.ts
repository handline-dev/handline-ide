// An account's own values setting.set writes, checked as the Go registry checks them (go/internal/settingsreg/defs.go KindOK and Bad).
import { badRequest } from '#src/errors.ts';

/** What an account's value goes back to on a reset. */
export const ACCOUNT_DEFAULTS: Record<string, unknown> = {
  label: '',
  recover: true,
  paused: false,
  cycle: false,
  cycle_end: null,
  plan_fee: null,
};

const LABEL_MAX = 40;
const MAX_FEE = 100_000;
const BOOLS = ['recover', 'paused', 'cycle'];
// A control, a tab, a newline, U+2028 or U+2029 (go/kit/textsafe HasUnsafe).
// eslint-disable-next-line no-control-regex
const UNSAFE = /[\u0000-\u001f\u007f-\u009f\u2028\u2029]/;

function validDay(s: string): boolean {
  const g = /^(?<y>\d{4})-(?<m>\d{2})-(?<d>\d{2})$/.exec(s)?.groups;
  if (!g) return false;
  const [y, m, d] = [Number(g.y), Number(g.m) - 1, Number(g.d)];
  const day = new Date(Date.UTC(y, m, d));
  return day.getUTCFullYear() === y && day.getUTCMonth() === m && day.getUTCDate() === d;
}

/** Why v is no value of the account key, '' when it is one. */
function bad(key: string, v: unknown): string {
  if (BOOLS.includes(key)) return typeof v === 'boolean' ? '' : `${key} takes a bool value`;
  if (key === 'plan_fee') {
    if (typeof v !== 'number' || !Number.isFinite(v)) return `${key} takes a number value`;
    return v >= 0 && v <= MAX_FEE ? '' : `plan_fee is a monthly fee in US dollars from 0 to ${MAX_FEE}; reset it for the plan's own`;
  }
  if (typeof v !== 'string') return `${key} takes a text value`;
  if (key === 'label' && (UNSAFE.test(v.trim()) || [...v.trim()].length > LABEL_MAX))
    return `label is one plain line of at most ${LABEL_MAX} characters`;
  if (key === 'cycle_end' && !validDay(v)) return 'cycle_end is a date as YYYY-MM-DD; reset it for none';
  return '';
}

/** The value setting.set writes at an account: its default on a reset, else the value given once it passes Go's checks. */
export function accountValue(key: string, p: Record<string, unknown>): unknown {
  if (!(key in ACCOUNT_DEFAULTS)) throw badRequest(`${key} is not kept at an account`, 'key');
  const reset = p.reset === true;
  if (reset === (p.value !== undefined && p.value !== null)) throw badRequest('give value or reset, not both', 'value');
  if (reset) return ACCOUNT_DEFAULTS[key];
  const why = bad(key, p.value);
  if (why) throw badRequest(why, 'value');
  return p.value;
}
