// A row's CPU and memory at its right end, in columns that line up down a list.
import { bytesText } from '@handline/app-core/devices';

export function UseFigures({ use }: { use: { cpu_pct: number; rss_bytes: number } | undefined }) {
  return (
    <>
      <span className="w-12 shrink-0 text-right font-normal text-muted tabular-nums">{use ? `${Math.round(use.cpu_pct)}%` : '–'}</span>
      <span className="w-20 shrink-0 text-right font-normal text-muted tabular-nums">{use ? bytesText(use.rss_bytes) : '–'}</span>
    </>
  );
}
