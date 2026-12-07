import { RotateCw } from 'lucide-react';
import { Button } from '#src/ui/Button.tsx';

/** A read that failed, with the chat's Retry beside it, so the place is never a dead end. */
export function LoadFailed({ what, retry, className = '' }: { what: string; retry: () => unknown; className?: string }) {
  return (
    <div className={`flex items-center gap-3 text-sm text-danger ${className}`}>
      {what} did not load
      <Button size="sm" variant="secondary" icon={<RotateCw />} onClick={() => void retry()}>
        Retry
      </Button>
    </div>
  );
}
