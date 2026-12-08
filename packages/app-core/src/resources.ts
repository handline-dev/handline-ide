// What the machine and each agent use (daemon.status resources): the status bar's one line and the admin view's rows, heaviest first.
import type { Resources } from '@handline/client';

const GB = 2 ** 30;
const MB = 2 ** 20;

/** The disk line turns red under the 10 GB where the daemon raises a card. */
export const LOW_DISK_BYTES = 10 * GB;

/** Bytes as the shortest honest figure: 3.6 GB, 420 MB. */
export function bytesText(n: number): string {
  if (n >= GB) return `${(n / GB).toFixed(n >= 10 * GB ? 0 : 1)} GB`;
  return `${Math.round(n / MB)} MB`;
}

export type UseRow = { agent: string; cpu: string; memory: string; cpuPct: number; rss: number };

/** One row per agent, the heaviest first (CPU, then memory, then name), and the totals line over them. */
export function useRows(r: Resources | null | undefined): { rows: UseRow[]; total: string } {
  const rows = Object.entries(r?.agents ?? {})
    .map(([agent, u]) => ({ agent, cpu: `${Math.round(u.cpu_pct)}%`, memory: bytesText(u.rss_bytes), cpuPct: u.cpu_pct, rss: u.rss_bytes }))
    .sort((a, b) => b.cpuPct - a.cpuPct || b.rss - a.rss || a.agent.localeCompare(b.agent));
  const cpu = rows.reduce((n, x) => n + x.cpuPct, 0);
  const rss = rows.reduce((n, x) => n + x.rss, 0);
  const n = rows.length;
  return { rows, total: `${n} agent${n === 1 ? '' : 's'} · CPU ${Math.round(cpu)}% · memory ${bytesText(rss)}` };
}

/** Agents by what they use now, heaviest first: CPU, then memory, then name, so the list holds still between equal reads. */
export function byLoad<T extends { agent: string; cpu_pct: number; rss_bytes: number }>(agents: readonly T[]): T[] {
  return [...agents].sort((a, b) => b.cpu_pct - a.cpu_pct || b.rss_bytes - a.rss_bytes || a.agent.localeCompare(b.agent));
}
