import { badRequest } from '#src/errors.ts';
import type { ModuleHost } from '#src/modules.ts';

const DAY_MS = 86_400_000;

function median(xs: number[]): number | null {
  if (xs.length === 0) return null;
  const s = [...xs].sort((a, b) => a - b);
  const m = Math.floor(s.length / 2);
  return s.length % 2 ? s[m] : (s[m - 1] + s[m]) / 2;
}

/** report.numbers on the fake: per day, the tasks finished and their median spend; it keeps no record of waits, visits, decisions or machines per day. */
export function reportNumbers(d: ModuleHost, p: Record<string, unknown>): unknown {
  const days = p.days;
  if (typeof days !== 'number' || !Number.isInteger(days) || days < 1 || days > 90) throw badRequest('days must be 1 to 90', 'days');
  const now = Date.parse(d.iso());
  const rows = d.tasks.all().filter((t) => t.state === 'done' && t.done);
  const out = Array.from({ length: days }, (_, i) => {
    const day = new Date(now - (days - 1 - i) * DAY_MS).toISOString().slice(0, 10);
    const done = rows.filter((t) => t.done!.startsWith(day) && t.spend?.usd);
    return {
      day,
      wait_median_s: null,
      waits_in_visit: { count: 0, median_s: null },
      waits_later: { count: 0, median_s: null },
      visits: { count: 0, median_s: null, waiting_median: null, answered_share: null },
      unasked_share: null,
      decisions: 0,
      by: { approval: 0, decision: 0, question: 0, permission: 0, proposal: 0 },
      finished: done.length,
      median_usd: median(done.map((t) => t.spend!.usd)),
      machines: done.length ? 1 : null,
    };
  });
  return { days: out, working_machines: 1 };
}
