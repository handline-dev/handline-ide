import { CloudOff, RotateCw } from 'lucide-react';
import { classify, sentence } from '@handline/app-data';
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

/** A read that failed, with Retry beside it, so the place is never a dead end. */
export function LoadFailed({ what, retry, error, busy = false, layout = 'line', className = '' }: Props) {
  const why = error === undefined ? '' : sentence(classify(error));
  const again = (
    <Button size="sm" variant="secondary" icon={<RotateCw />} busy={busy} onClick={() => void retry()}>
      Retry
    </Button>
  );
  if (layout === 'page')
    return (
      <div role="alert" className={`flex max-w-md flex-col items-center gap-2 p-6 text-center ${className}`}>
        <CloudOff className="size-6 text-muted" aria-hidden />
        <p className="text-sm font-medium text-fg">{what} did not load</p>
        {why && <p className="line-clamp-2 text-xs text-muted">{why}</p>}
        <div className="mt-2">{again}</div>
      </div>
    );
  return (
    <div role="alert" className={`flex min-w-0 items-center gap-2 py-2 text-sm ${className}`}>
      <CloudOff className="size-4 shrink-0 text-muted" aria-hidden />
      <div className="flex min-w-0 flex-1 flex-col">
        <span className="text-fg">{what} did not load</span>
        {why && <span className="break-words text-xs text-muted">{why}</span>}
      </div>
      {again}
    </div>
  );
}
