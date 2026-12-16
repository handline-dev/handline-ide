// The Tasks page's daily report: what finished today, what it cost, the costliest task, and what waits for the founder now (the live count
// every surface shows).
import { CircleCheck, CircleDollarSign, Hand, TriangleAlert } from 'lucide-react';
import type { ReactNode } from 'react';
import { APP_LOCALE } from '@handline/app-core/shared';
import { useRead } from '@handline/app-data';
import { taskOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { Button } from '#src/ui/Button.tsx';
import { usd } from '#src/tools/taskCost.tsx';
import { DayNumbers } from '#src/report/DayNumbers.tsx';
import { useTurnByNeed, useTurnCount } from '#src/requests/shared.tsx';
import { YOUR_TURN } from '@handline/app-ui';
import { needParts } from '#src/requests/words.ts';

const dayWord = (day: string) => new Date(`${day} 12:00`).toLocaleDateString(APP_LOCALE, { day: 'numeric', month: 'short' });

function Line({ icon, label, children }: { icon: ReactNode; label: string; children: ReactNode }) {
  return (
    <div className="flex min-h-10 items-center gap-3 border-t border-border py-1.5 text-sm first:border-t-0">
      <span className="shrink-0 text-muted">{icon}</span>
      <span className="w-28 shrink-0 text-fg">{label}</span>
      <span className="flex min-w-0 flex-1 items-center gap-2">{children}</span>
    </div>
  );
}

export function DayReport() {
  const r = useRead('report.day', {}).data;
  const requests = useOpenable('requests');
  const costliest = useOpenable(taskOf(r?.costliest?.task ?? 0));
  const turn = useTurnCount();
  const by = useTurnByNeed();
  const needs = needParts(by).join(' · ');
  if (!r) return null;
  const c = r.costliest;
  return (
    <section className="flex flex-col gap-1">
      <h2 className="text-xs font-medium text-muted">Daily report · {dayWord(r.day)}</h2>
      <div className="mb-3 mt-2">
        <DayNumbers />
      </div>
      <div className="rounded-lg border border-border px-3">
        <Line icon={<CircleCheck size={14} />} label="Finished">
          <b>{r.finished} tasks</b>
        </Line>
        <Line icon={<CircleDollarSign size={14} />} label="Spend">
          <b>{usd(r.usd)}</b>
        </Line>
        {c && (
          <Line icon={<TriangleAlert size={14} />} label="Costliest">
            <button type="button" {...costliest} className="min-w-0 truncate text-left hover:underline">
              <span className="mr-1 text-muted">T{c.task}</span>
              {c.title}
            </button>
            <span className="shrink-0 tabular-nums">{usd(c.usd)}</span>
          </Line>
        )}
        <Line icon={<Hand size={14} />} label={YOUR_TURN}>
          <b>{turn}</b>
          <span className="flex-1 truncate text-muted">{needs}</span>
          {turn > 0 && <Button {...requests}>Open</Button>}
        </Line>
      </div>
    </section>
  );
}
