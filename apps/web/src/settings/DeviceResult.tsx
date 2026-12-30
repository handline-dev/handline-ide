// How a machine's last Update or make-main ended, kept on its row until it is dismissed or tried again: a red line under the name in the
// list, and an error card with Dismiss and Try again at the top of its page.
import { useWrite } from '@handline/app-data';
import type { Node } from '@handline/client';
import { CircleAlert, RotateCw, X } from 'lucide-react';
import type { DeviceRow, useDevices } from '#src/settings/data/devices.ts';
import { refused } from '#src/settings/DeviceControls.tsx';
import { Button } from '#src/ui/Button.tsx';
import { FailureCard } from '#src/ui/FailureCard.tsx';
import { Appearing } from '#src/ui/Grow.tsx';

type LastAction = NonNullable<Node['last_action']>;

const WORD = { update: "Didn't update", make_main: "Tasks didn't move here" } as const;

/** The machine's failed Update or make-main that is not dismissed, else nothing: a running one shows in the row's own cell. */
export function failedOn(row: DeviceRow): (LastAction & { kind: keyof typeof WORD }) | undefined {
  const last = row.node?.last_action;
  return last && last.state === 'failed' && (last.kind === 'update' || last.kind === 'make_main')
    ? { ...last, kind: last.kind }
    : undefined;
}

/** Under the device's name in the list. */
export function DeviceFailedLine({ row }: { row: DeviceRow }) {
  const failed = failedOn(row);
  if (!failed) return null;
  return (
    <span className="flex min-w-0 items-center gap-1 text-xs text-danger">
      <CircleAlert size={12} className="shrink-0" />
      <span className="truncate">{`${WORD[failed.kind]} · ${failed.said}`}</span>
    </span>
  );
}

/** On the device's page above everything else. Try again is offered for an update; a move is pressed again from Settings > Data, with its window. */
export function DeviceFailedCard({ row, q }: { row: DeviceRow; q: ReturnType<typeof useDevices> }) {
  const dismiss = useWrite('action.dismiss');
  const failed = failedOn(row);
  return (
    <Appearing gap={6}>
      {failed && (
        <FailureCard
          failure={{ line: `${WORD[failed.kind]} · ${failed.said}` }}
          actions={
            <>
              <Button size="sm" icon={<X />} busy={dismiss.isPending} onClick={() => dismiss.mutate({ action: failed.id })}>
                Dismiss
              </Button>
              {failed.kind === 'update' && row.may.includes('update') && (
                <Button
                  size="sm"
                  variant="primary"
                  icon={<RotateCw />}
                  disabled={q.pending !== null}
                  onClick={() => void q.update(row).catch(refused)}
                >
                  Try again
                </Button>
              )}
            </>
          }
        />
      )}
    </Appearing>
  );
}
