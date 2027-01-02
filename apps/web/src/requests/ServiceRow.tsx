// This Mac's background service while it is stopped: one Alerts row with Start, drawn from the shell, since the daemon is what is down.
import { ServerOff } from 'lucide-react';
import { useService } from '#src/settings/data/service.ts';
import { Button } from '#src/ui/Button.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';

/** This Mac's service while it is stopped or failed; null else, and in a browser, where the shell is absent. */
export function useDownService() {
  const v = useService();
  return v && (v.state === 'stopped' || v.state === 'failed') ? v : null;
}

/** The service is passed in, so a row on its way out keeps what it said. */
export function ServiceRow({ service: v, rowsBelow }: { service: NonNullable<ReturnType<typeof useDownService>>; rowsBelow: boolean }) {
  const start = () => void v.start().catch((e: unknown) => toastFailed('Did not start', e));
  return (
    <div className={`flex items-center gap-2.5 py-3 pr-1.5 pl-2 ${rowsBelow ? 'border-b border-border' : ''}`}>
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="flex min-w-0 items-baseline gap-2">
          <span className="grid h-lh w-4 shrink-0 self-start place-items-center">
            <ServerOff size={16} className="text-danger" />
          </span>
          <span className="font-medium break-words text-fg">Background service stopped</span>
        </span>
        {v.reason && <span className="line-clamp-2 break-words text-muted">{v.reason}</span>}
      </span>
      <Button size="sm" disabled={v.pending !== null} onClick={start}>
        Start
      </Button>
    </div>
  );
}
