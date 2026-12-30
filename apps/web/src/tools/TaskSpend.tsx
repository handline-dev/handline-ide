// Under a task's clock: what its model calls cost at list price (task.get's spend, the task and its sub-tasks). A click shows who and
// which model. A task change notice carries no cost, so the figure is the one the page last read.
import { spendShares, taskCostText, tokenText, unpricedTotal, usdText } from '@handline/app-core/tasks';
import { useNameOf } from '@handline/app-data';
import type { TaskDetail } from '@handline/client';
import { shortLength } from '@handline/app-core/shared';
import { Popover } from '#src/ui/Popover.tsx';

/** One side of the cost: its rows, largest first, each with its dollars and its share. */
function Shares({ title, by, word }: { title: string; by: Record<string, number>; word: (key: string) => string }) {
  const rows = spendShares(by);
  if (!rows.length) return null;
  return (
    <section className="flex flex-col">
      <h3 className="text-xs text-muted">{title}</h3>
      <ul className="flex flex-col">
        {rows.map((r) => (
          <li key={r.key} className="flex h-7 items-center gap-2">
            <span className="min-w-0 flex-1 truncate">{word(r.key)}</span>
            <span className="text-muted tabular-nums">{usdText(r.usd)}</span>
            <span className="w-9 text-right text-xs text-muted tabular-nums">{Math.round(r.share * 100)}%</span>
          </li>
        ))}
      </ul>
    </section>
  );
}

const KINDS = [
  ['input', 'Input'],
  ['output', 'Output'],
  ['cache_read', 'Cache read'],
  ['cache_write', 'Cache write'],
] as const;

/** The tokens a task used at no known price, by kind; the kinds it used none of are left out. */
function Unpriced({ tokens }: { tokens: NonNullable<TaskDetail['spend']>['unpriced_tokens'] }) {
  const rows = KINDS.filter(([k]) => tokens[k] > 0);
  return (
    <section className="flex flex-col">
      <h3 className="text-xs text-muted">Unknown price · {tokenText(unpricedTotal(tokens))} tokens</h3>
      <ul className="flex flex-col">
        {rows.map(([k, label]) => (
          <li key={k} className="flex h-7 items-center gap-2">
            <span className="min-w-0 flex-1 truncate">{label}</span>
            <span className="text-muted tabular-nums">{tokenText(tokens[k])}</span>
          </li>
        ))}
      </ul>
    </section>
  );
}

/** Nothing for a task no call was charged to. */
export function TaskSpend({ spend }: { spend: TaskDetail['spend'] }) {
  const nameOf = useNameOf();
  if (!spend) return null;
  const unknown = unpricedTotal(spend.unpriced_tokens);
  const priced = spend.usd > 0;
  if (!priced && !unknown) return null;
  return (
    <Popover
      trigger={
        <button type="button" className="-mx-2 w-fit rounded-md px-2 py-0.5 text-left text-xs text-muted hover:bg-hover/30">
          {taskCostText(spend)}
        </button>
      }
    >
      <div className="flex w-72 flex-col gap-3">
        <div className="flex items-baseline justify-between gap-3">
          <span className="font-medium">
            {priced ? (
              <>
                {usdText(spend.usd)} <span className="font-normal text-muted">at list prices</span>
              </>
            ) : (
              <>
                {tokenText(unknown)} <span className="font-normal text-muted">tokens at unknown price</span>
              </>
            )}
          </span>
          {spend.minutes > 0 && <span className="text-muted">{shortLength(spend.minutes * 60)} of calls</span>}
        </div>
        {priced && <p className="text-xs text-muted">List price · subscriptions not billed</p>}
        {priced && <Shares title="By agent" by={spend.by_agent} word={(k) => (k ? nameOf(k) : 'No agent')} />}
        {priced && <Shares title="By model" by={spend.by_model} word={(k) => k || 'Unknown model'} />}
        {unknown > 0 && <Unpriced tokens={spend.unpriced_tokens} />}
      </div>
    </Popover>
  );
}
