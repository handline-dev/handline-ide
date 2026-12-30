// The outlook of one tool's accounts. A point of one tool's week is not the work of a point of another's, so nothing here sums them. Pure.
import { usd } from '@handline/app-core/shared';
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

/** The order tools are listed in; one not named here comes after, by name. */
const FIRST = ['claude', 'codex'];
const rank = (vendor: string) => (FIRST.includes(vendor) ? FIRST.indexOf(vendor) : FIRST.length);

/** The accounts grouped by tool, Claude first, each group in the order given. */
export function byTool<A extends { vendor: string }>(accounts: readonly A[]): { vendor: string; accounts: A[] }[] {
  const vendors = [...new Set(accounts.map((a) => a.vendor))].sort((a, b) => rank(a) - rank(b) || a.localeCompare(b));
  return vendors.map((vendor) => ({ vendor, accounts: accounts.filter((a) => a.vendor === vendor) }));
}

/** A stretch of a line carried on flat from a reading, `read` the time of that reading. */
export type Unread = { from: string; to: string; left: number; read: string };

/** A line read only at a tool's own turns, as the colour line (a null level parts it) and the stretches between readings further apart than
 *  `gap` ms, or from the last reading to now, that only carry its last level on. */
export function partAtReading(
  t: Pick<VendorOutlook, 'trace' | 'readings' | 'read_at'> & { now: string },
  gap: number,
): { line: Level[]; unread: Unread[] } {
  const times = t.readings.map((r) => r.at);
  const last = times.at(-1) ?? t.read_at;
  const start = t.trace[0]?.at;
  if (!last || !start) return { line: t.trace, unread: [] };
  const ms = Date.parse;
  const edges = [...(times.length ? times : [last]), t.now].map((read, i, all) => ({ read, end: all[i + 1] }));
  const unread = edges.flatMap(({ read, end }) => {
    if (!end || ms(end) - ms(read) <= gap) return [];
    const from = ms(read) < ms(start) ? start : read;
    const left = t.trace.filter((p) => ms(p.at) <= ms(from)).at(-1)?.left ?? t.trace[0].left;
    // Readings from before the trace begins leave no stretch on it.
    return left === null || ms(end) <= ms(from) ? [] : [{ from, to: end, left, read }];
  });
  const inside = (p: Level) => unread.find((u) => ms(u.from) < ms(p.at) && (u.to === t.now ? true : ms(p.at) < ms(u.to)));
  const line: Level[] = [];
  const add = (p: Level) => {
    const prev = line.at(-1);
    if (prev?.at !== p.at || prev.left !== p.left) line.push(p);
  };
  // The colour line runs up to where a grey stretch starts and starts again where it ends: a thinned trace has no point of its own
  // at either, and can pass several stretches between two points.
  const carry = (u: Unread) => {
    add({ at: u.from, left: u.left });
    if (u.to === t.now) return;
    add({ at: u.to, left: null });
    add({ at: u.to, left: u.left });
  };
  let next = 0;
  for (const p of t.trace) {
    if (inside(p)) continue;
    while (unread[next] && unread[next].to !== t.now && ms(p.at) >= ms(unread[next].to)) carry(unread[next++]);
    add(p);
  }
  unread.slice(next).forEach(carry);
  return { line, unread };
}

/** `name` is empty where only one tool is shown. */
type Lost = { name: string; usd: number; at: string; several: boolean };

/** What goes unused at the resets, one tool's by its time ("Claude $5.54 goes unused at reset Wed 22:14"), several tools' without; null with none. */
export function unusedWords(lost: readonly Lost[], day: (iso: string) => string): string | null {
  if (lost.length > 1) return `${lost.map((l) => `${l.name} ${usd(l.usd)}`).join(' · ')} go unused`;
  const [one] = lost;
  return one ? `${one.name && `${one.name} `}${usd(one.usd)} goes unused ${one.several ? 'by' : 'at reset'} ${day(one.at)}` : null;
}
