// The outlook of one tool's accounts. A point of one tool's week is not the work of a point of another's, so nothing here sums them. Pure.
import type { Outlook } from '@handline/client';

type VendorOutlook = NonNullable<Outlook['by_vendor']>[number];
type Level = { at: string; left: number | null };

/** One tool's own line, budget and account rows, in the shape the outlook's sums read. */
export type ToolOutlook = VendorOutlook & Pick<Outlook, 'now' | 'by_account'>;

export function toolOutlook(o: Pick<Outlook, 'now' | 'by_account' | 'by_vendor'> | undefined, vendor: string): ToolOutlook | null {
  const own = o?.by_vendor?.find((v) => v.vendor === vendor);
  if (!o || !own) return null;
  return { ...own, now: o.now, by_account: (o.by_account ?? []).filter((a) => a.vendor === vendor) };
}

/** Every tool's metered accounts in plan money. */
export const meteredAccounts = (o: Pick<Outlook, 'by_vendor'> | undefined): VendorOutlook['budget']['accounts'] =>
  (o?.by_vendor ?? []).flatMap((v) => v.budget.accounts);

/** The order tools are listed in; one not named here comes after, by name. */
const FIRST = ['claude', 'codex'];
const rank = (vendor: string) => (FIRST.includes(vendor) ? FIRST.indexOf(vendor) : FIRST.length);

/** The accounts grouped by tool, Claude first, each group in the order given. */
export function byTool<A extends { vendor: string }>(accounts: readonly A[]): { vendor: string; accounts: A[] }[] {
  const vendors = [...new Set(accounts.map((a) => a.vendor))].sort((a, b) => rank(a) - rank(b) || a.localeCompare(b));
  return vendors.map((vendor) => ({ vendor, accounts: accounts.filter((a) => a.vendor === vendor) }));
}

/** A line read only at a tool's own turns, parted at its last reading: `read` up to it, `since` what is only carried on to now. */
export function partAtReading(t: Pick<VendorOutlook, 'trace' | 'readings' | 'read_at'>): { read: Level[]; since: Level[] } {
  const last = t.readings.at(-1)?.at ?? t.read_at;
  if (!last) return { read: t.trace, since: [] };
  const read = t.trace.filter((p) => Date.parse(p.at) <= Date.parse(last));
  const after = t.trace.filter((p) => Date.parse(p.at) > Date.parse(last));
  const end = read.at(-1);
  return { read, since: after.length && end ? [{ at: last, left: end.left }, ...after] : after };
}

/** `name` is empty where only one tool is shown. */
type Lost = { name: string; usd: number; at: string; several: boolean };

/** What goes unused at the resets, one tool's by its time ("Claude $5.54 goes unused at reset Wed 22:14"), several tools' without; null with none. */
export function unusedWords(lost: readonly Lost[], day: (iso: string) => string): string | null {
  const usd = (n: number) => `$${n.toFixed(2)}`;
  if (lost.length > 1) return `${lost.map((l) => `${l.name} ${usd(l.usd)}`).join(' · ')} go unused`;
  const [one] = lost;
  return one ? `${one.name && `${one.name} `}${usd(one.usd)} goes unused ${one.several ? 'by' : 'at reset'} ${day(one.at)}` : null;
}
