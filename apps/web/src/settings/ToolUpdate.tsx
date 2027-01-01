import { useWrite } from '@handline/app-data';
import { useStore } from '@handline/app-react';
import { Copy, RefreshCw, TriangleAlert } from 'lucide-react';
import { useEffect, useState, type ReactNode } from 'react';
import type { DeviceRow } from '#src/settings/data/devices.ts';
import { Button, useAction } from '#src/ui/Button.tsx';
import { CommandText } from '#src/ui/CommandText.tsx';
import { useCopy } from '#src/ui/copy.ts';
import { Spinner } from '#src/ui/Loading.tsx';
import { ModalFrame, openModal } from '#src/ui/modal.tsx';
import { uuid } from '#src/ui/uuid.ts';
import { failureOf } from '#src/ui/toastFailed.ts';

type Blocker = DeviceRow['blockers'][number];

function Detail({ row, blocker, close }: { row: DeviceRow; blocker: Blocker; close: () => void }) {
  const store = useStore();
  const copied = useCopy();
  const [detail, setDetail] = useState<{ command: string; output: string } | null>(null);
  const [error, setError] = useState<ReturnType<typeof failureOf> | null>(null);
  useEffect(() => {
    let active = true;
    void store.client
      .call('device.cli_update', { device: row.id, vendor: blocker.vendor ?? '' })
      .then((result) => {
        if (active) setDetail(result);
      })
      .catch((reason: unknown) => {
        if (active) setError(failureOf(reason));
      });
    return () => {
      active = false;
    };
  }, [store, row.id, blocker.vendor]);
  const name = blocker.vendor === 'claude' ? 'Claude Code' : 'Codex';
  return (
    <ModalFrame
      title={`${name} not updated`}
      onClose={close}
      error={error}
      footer={
        detail?.command ? (
          <Button variant="primary" icon={<Copy />} onClick={() => copied.copy(detail.command, 'command')}>
            {copied.copied ? 'Copied' : 'Copy command'}
          </Button>
        ) : undefined
      }
    >
      <div className="flex flex-col gap-3 text-sm">
        <p>{blocker.update_action?.said}</p>
        {detail?.command && (
          <div>
            <span className="text-xs text-muted">Run it on {row.name}</span>
            <CommandText text={detail.command} />
          </div>
        )}
        {detail?.output && (
          <div>
            <span className="text-xs text-muted">Output</span>
            <CommandText text={detail.output} />
          </div>
        )}
      </div>
    </ModalFrame>
  );
}

const openDetail = (row: DeviceRow, blocker: Blocker) =>
  void openModal((close) => <Detail row={row} blocker={blocker} close={() => close()} />);

export function ToolUpdate({ row, blocker, stopped }: { row: DeviceRow; blocker: Blocker; stopped: ReactNode }) {
  const update = useWrite('device.update_cli');
  const press = useAction();
  const action = blocker.update_action;
  const running = action?.state === 'running' || update.isPending || press.busy;
  const failed = action?.state === 'failed';
  const allowed = row.may.includes('update');
  const count = action?.progress?.of;
  const runningLine =
    action?.stage === 'waiting'
      ? `Waiting for ${count === undefined ? '' : `${count} `}${count === 1 ? 'agent' : 'agents'} to finish`
      : 'Updating…';
  const line = running ? runningLine : failed ? 'Not updated' : blocker.can_update === false ? `Update it on ${row.name}` : blocker.detail;
  return (
    <div className="flex min-h-11 items-center gap-3 px-4 py-1.5 text-sm">
      {running ? <Spinner size={14} /> : <TriangleAlert size={14} className="shrink-0 text-warning-text" />}
      <span className="flex min-w-0 flex-1 flex-col gap-x-4 @lg:flex-row @lg:items-center">
        <span className="flex min-w-0 flex-1 flex-col">
          <span>{blocker.text}</span>
          <span className="text-xs text-muted">
            {line}
            {failed && allowed && (
              <>
                {' '}
                ·{' '}
                <button type="button" className="text-accent hover:underline" onClick={() => openDetail(row, blocker)}>
                  Details
                </button>
              </>
            )}
          </span>
        </span>
        {stopped}
      </span>
      {allowed && blocker.can_update !== false && !running && (
        <Button
          icon={<RefreshCw />}
          onClick={() => void press.go(() => update.mutateAsync({ device: row.id, vendor: blocker.vendor ?? '', request_id: uuid() }))}
        >
          Update
        </Button>
      )}
    </div>
  );
}
