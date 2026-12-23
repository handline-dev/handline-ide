// What the machine and each agent use (daemon.status resources): the status bar's one line and the admin view's rows, heaviest first.
import type { Resources } from '@handline/client';
import { bytesText } from '#src/amounts.ts';

export type UseRow = { agent: string; cpu: string; memory: string; cpuPct: number; rss: number };

/** One row per agent, the heaviest first (CPU, then memory, then name). */
export function useRows(r: Resources | null | undefined): { rows: UseRow[] } {
  const rows = Object.entries(r?.agents ?? {})
    .map(([agent, u]) => ({ agent, cpu: `${Math.round(u.cpu_pct)}%`, memory: bytesText(u.rss_bytes), cpuPct: u.cpu_pct, rss: u.rss_bytes }))
    .sort((a, b) => b.cpuPct - a.cpuPct || b.rss - a.rss || a.agent.localeCompare(b.agent));
  return { rows };
}
