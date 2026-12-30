// The rows about a device that holds work up: a login it misses, or it is offline.
import { Line } from '#src/requests/Line.tsx';
import { agentsWait, tasksWait, useLoginNeed, type LoginNeed } from '@handline/app-data';
import type { PendingRequest, RequestsViewRow } from '@handline/client';
import { turnRow } from '@handline/app-core/requests';
import { ArrowLeftRight, CloudOff, KeyRound } from 'lucide-react';
import { type ReactNode } from 'react';
import { Button } from '#src/ui/Button.tsx';
import { openTakeOver } from '#src/tools/TakeOverDialog.tsx';
import { agoOrDate } from '@handline/app-core/shared';
import { openSettings } from '#src/settings/open.ts';
import { useCluster } from '#src/connection/clusters.tsx';
import { LoginActions } from '#src/usage/LoginNeed.tsx';
import { Spinner } from '#src/ui/Loading.tsx';

export type TurnLineProps = {
  /** The bar's Your turn popover: it notices, so no new-tab button. */
  peek?: boolean;
  word?: ReactNode;
  p: PendingRequest;
  onOpened?: () => void;
  until?: string;
  full?: boolean;
  onPick?: () => void;
  chosen?: boolean;
};

/** A login agents wait for on a device: how many wait, and the account and Log in under it. It opens the device's page. */
export function LoginLine({ p, need, full, peek, word, onOpened }: TurnLineProps & { need: LoginNeed }) {
  const { title, running, failed } = useLoginNeed(need);
  const cluster = useCluster();
  const agents = (p as RequestsViewRow).agents?.length ?? 0;
  return (
    <Line
      mark={!full || (p as RequestsViewRow).new === true}
      peek={peek}
      row={turnRow(p)}
      word={word}
      title={title}
      icon={running ? <Spinner /> : <KeyRound size={16} className="text-muted" />}
      meta={agentsWait(agents)}
      {...(full && {
        lead: '',
        wait: agoOrDate(p.last_at),
        below: (
          <span className="flex flex-col items-start gap-2 px-2 pb-3">
            {failed && <span className="break-words text-danger">{failed}</span>}
            <LoginActions need={need} />
          </span>
        ),
      })}
      opens={null}
      here={() => openSettings({ section: 'devices', device: need.machine, cluster })}
      onOpen={onOpened}
    />
  );
}

/** A device offline with tasks waiting on it: how many, how long, and Take over under it. It opens the device's page. */
export function OfflineLine({
  p,
  offline,
  full,
  peek,
  word,
  until,
  onOpened,
}: TurnLineProps & { offline: NonNullable<RequestsViewRow['offline_device']> }) {
  const cluster = useCluster();
  return (
    <Line
      mark={!full || (p as RequestsViewRow).new === true}
      peek={peek}
      row={turnRow(p)}
      word={word}
      title={p.title}
      icon={<CloudOff size={16} className="text-muted" />}
      meta={tasksWait(offline.tasks.length)}
      {...(full && {
        lead: '',
        wait: until ?? agoOrDate(offline.since),
        below: (
          <span className="flex flex-col items-start gap-2 px-2 pb-3">
            <Button variant="primary" icon={<ArrowLeftRight />} onClick={() => void openTakeOver(offline.tasks)}>
              Take over
            </Button>
          </span>
        ),
      })}
      opens={null}
      here={() => openSettings({ section: 'devices', device: offline.node, cluster })}
      onOpen={onOpened}
    />
  );
}
