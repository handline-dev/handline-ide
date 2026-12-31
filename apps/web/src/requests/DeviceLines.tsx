// The rows about a device that holds work up: a login it misses, or it is offline.
import { Line } from '#src/requests/Line.tsx';
import { agentsWait, tasksWait, useLoginNeed, type LoginNeed } from '@handline/app-data';
import type { PendingRequest, RequestsViewRow } from '@handline/client';
import { turnRow } from '@handline/app-core/requests';
import { ArrowLeftRight, CloudOff, KeyRound, RotateCw } from 'lucide-react';
import { useEffect, useState, type ReactNode } from 'react';
import { toast } from '#src/ui/toast.tsx';
import { useLoginWindow } from '#src/usage/LoginSteps.tsx';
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

/** A login that fails while its row is listed is told where the app tells failures, not in the row. */
function useLoginFailureToast(need: LoginNeed, seen: { running?: string; full?: boolean }) {
  const { running, full } = seen;
  const { accounts } = useLoginNeed(need);
  const login = useLoginWindow();
  // The account seen logging in: a failure from before the row was shown is old news.
  const [tried, setTried] = useState(running);
  if (running && running !== tried) setTried(running);
  // That account's own failure: another account may still carry an older one.
  const last = accounts.find((a) => a.name === tried)?.login;
  const failed = last?.state === 'failed' ? `Login failed: ${last.reason ?? ''}` : undefined;
  useEffect(() => {
    const account = tried;
    if (!full || running || !failed || !account) return;
    const again = () => void login.open({ account, vendor: need.vendor, machine: need.machine });
    toast(failed, { tone: 'warning', ms: null, action: { label: 'Try again', icon: <RotateCw />, run: again } });
  }, [running, failed, full]); // eslint-disable-line react-hooks/exhaustive-deps
}

/** A login agents wait for on a device: how many wait, and the account and Log in at its corner. It opens the device's page. */
export function LoginLine({ p, need, full, peek, word, onOpened }: TurnLineProps & { need: LoginNeed }) {
  const { title, running } = useLoginNeed(need);
  useLoginFailureToast(need, { running: running?.name, full });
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
        answers: <LoginActions need={need} />,
      })}
      opens={null}
      here={() => openSettings({ section: 'devices', device: need.machine, cluster })}
      onOpen={onOpened}
    />
  );
}

/** A device offline with tasks waiting on it: how many, how long, and Change device at its corner. It opens the device's page. */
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
        answers: (
          <Button variant="primary" icon={<ArrowLeftRight />} onClick={() => void openTakeOver(offline.tasks)}>
            Change device
          </Button>
        ),
      })}
      opens={null}
      here={() => openSettings({ section: 'devices', device: offline.node, cluster })}
      onOpen={onOpened}
    />
  );
}
