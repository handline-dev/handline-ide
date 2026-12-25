import { CloudOff, RotateCw } from 'lucide-react';
import { classify, sentence } from '@handline/app-data';
import { useUnreachableWords } from '#src/connection/master.tsx';
import { useMainUpdating } from '#src/connection/mainUpdating.ts';
import { Spinner } from '#src/ui/Loading.tsx';
import { Button } from '#src/ui/Button.tsx';

type Props = {
  what: string;
  retry: () => unknown;
  /** The failed read's error: its reason shows as one muted line. */
  error?: unknown;
  /** Retry spins while the read runs again. */
  busy?: boolean;
  /** 'page' centres it in an empty place; 'line' sits in a list or panel. */
  layout?: 'page' | 'line';
  className?: string;
};

/** A read that failed, with Retry beside it, so the place is never a dead end. One that failed for want of a connection says whom it
 * cannot reach. */
export function LoadFailed({ what, retry, error, busy = false, layout = 'line', className = '' }: Props) {
  const unreachable = useUnreachableWords();
  const updating = useMainUpdating();
  // While the main computer updates, the page comes back by itself: nothing to retry.
  const comesBack = `The ${what.toLowerCase()} comes back by itself when it restarts`; // copy-ok: the agreed line while the main computer updates
  if (updating)
    return (
      <div role="status" className={`flex min-w-0 max-w-md flex-col items-center gap-1 p-6 text-center ${className}`}>
        <Spinner size={16} className="text-muted" />
        <p className="text-sm font-medium text-fg">{`${updating.name} is updating`}</p>
        <p className="text-xs text-muted">{comesBack}</p>
      </div>
    );
  const failure = error === undefined ? null : classify(error);
  const why = !failure ? '' : failure.kind === 'transport' ? unreachable : sentence(failure);
  const again = (
    <Button size="sm" variant="secondary" icon={<RotateCw />} busy={busy} onClick={() => void retry()}>
      Retry
    </Button>
  );
  if (layout === 'page')
    return (
      <div role="alert" className={`flex min-w-0 max-w-md flex-col items-center gap-2 p-6 text-center ${className}`}>
        <CloudOff className="size-6 shrink-0 text-muted" aria-hidden />
        <p className="max-w-full break-words text-sm font-medium text-fg">{what} did not load</p>
        {why && <p className="line-clamp-3 max-w-full break-words text-xs text-muted">{why}</p>}
        <div className="mt-2">{again}</div>
      </div>
    );
  return (
    <div role="alert" className={`@container min-w-0 py-2 text-sm ${className}`}>
      <div className="flex flex-wrap items-center gap-2 @[240px]:flex-nowrap">
        <CloudOff className="size-4 shrink-0 text-muted" aria-hidden />
        <div className="flex min-w-0 flex-1 flex-col">
          <span className="break-words text-fg">{what} did not load</span>
          {why && <span className="line-clamp-3 break-words text-xs text-muted">{why}</span>}
        </div>
        <div className="basis-full pl-6 @[240px]:basis-auto @[240px]:pl-0">{again}</div>
      </div>
    </div>
  );
}
