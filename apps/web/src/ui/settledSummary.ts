// A bulk press where some items had already ended elsewhere: those count as done, and one line says how many.
import { settledOf, type Settled } from '@handline/app-data';
import { Info } from 'lucide-react';
import { createElement } from 'react';
import { toast } from '#src/ui/toast.tsx';

export type Tally = { done: number; settled: Settled[] };

export const newTally = (): Tally => ({ done: 0, settled: [] });

/** Run one item of a bulk press: success or an already-ended refusal is counted, any other failure is thrown. */
export async function countOne(tally: Tally, run: () => Promise<unknown>): Promise<void> {
  try {
    await run();
    tally.done += 1;
  } catch (e) {
    const settled = settledOf(e);
    if (!settled) throw e;
    tally.settled.push(settled);
  }
}

/** "12 removed · 1 already removed on iPhone"; nothing when no item had ended elsewhere (the press's own result shows). */
export function toastSettledSummary(tally: Tally, verb: string) {
  if (!tally.settled.length) return;
  const devices = [...new Set(tally.settled.map((s) => s.device).filter(Boolean))];
  const where = devices.length === 1 ? ` on ${devices[0]}` : devices.length > 1 ? ' elsewhere' : '';
  const first = `${tally.done} ${verb}`;
  const rest = `${tally.settled.length} already ${verb}${where}`;
  toast(tally.done ? `${first} · ${rest}` : rest, { icon: createElement(Info, { size: 14, className: 'text-muted' }) });
}
