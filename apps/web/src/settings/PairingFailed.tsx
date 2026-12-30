// How the last attempt to connect a device ended, when it failed: kept on the Devices page after the Connect window closes, until the next
// try or Dismiss.
import { useRead, useWrite } from '@handline/app-data';
import { CircleAlert, RotateCw, X } from 'lucide-react';
import { openPairSheet } from '#src/settings/PairSheet.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Appearing } from '#src/ui/Grow.tsx';

export function PairingFailed() {
  const last = useRead('devices.list', {}).data?.last_pairing;
  const dismiss = useWrite('action.dismiss');
  return (
    <Appearing gap={6}>
      {last?.state === 'failed' && (
        <div className="flex min-h-8 min-w-0 items-center gap-2 text-sm text-danger">
          <CircleAlert size={14} className="shrink-0" />
          <span className="truncate">{`Didn't connect a device · ${last.said}`}</span>
          <Button size="sm" icon={<RotateCw />} onClick={() => void openPairSheet()}>
            Try again
          </Button>
          <Button size="sm" icon={<X />} busy={dismiss.isPending} onClick={() => dismiss.mutate({ action: last.id })}>
            Dismiss
          </Button>
        </div>
      )}
    </Appearing>
  );
}
