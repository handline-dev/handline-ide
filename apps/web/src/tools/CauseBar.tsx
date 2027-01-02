// What holds a task, on its own page: the cause in one line and the button that gets past it, in the chat's bar.
import { standbyOf } from '@handline/app-core/shared';
import { sendOfTask } from '@handline/app-core/tasks';
import { useHoldNames, useRead, useSentTask, useTaskBar, useTaskPlace, useWrite } from '@handline/app-data';
import type { TaskDetail } from '@handline/client';
import { ArrowLeftRight, Clock, CloudOff, Gauge, Hourglass, KeyRound, Play } from 'lucide-react';
import { ChangeAccount } from '#src/chat/agent/SwitchPick.tsx';
import { useLost } from '#src/connection/lost.ts';
import { openSettings } from '#src/settings/open.ts';
import { useDevices } from '#src/settings/data/devices.ts';
import { ModeMenu } from '#src/settings/ThisMacMode.tsx';
import { MoveMenu } from '#src/tools/RunsOn.tsx';
import { StartNow } from '#src/tools/StartNow.tsx';
import { Bar, BarWords } from '#src/ui/Bar.tsx';
import { Button } from '#src/ui/Button.tsx';

type TaskCause = NonNullable<ReturnType<typeof useTaskBar>['bar']>;
/** `standby`: its Mac is on Standby, which may also be undone here (`mode`). */
type Cause = Omit<TaskCause, 'kind'> & { kind: TaskCause['kind'] | 'standby'; mode?: boolean };

const MARK = { busy: Hourglass, offline: CloudOff, limit: Gauge, failed: Clock, standby: Clock } as const;

/** The bar of `t` as its page shows it, and the task it waits behind. On the reader's own turn (`mine`) only a device that is offline
 *  or did not start it is worth a bar. */
export function useCause(t: TaskDetail | undefined, mine: boolean) {
  const { bar: other, behind } = useTaskBar(t);
  const standby = useStandbyCause(t);
  const sentTask = useSentTask(t);
  const sent = !!sentTask && !!sendOfTask(sentTask);
  // Once sent to a device it waits for none. A start that failed and a device that is offline say more than the mode does.
  const bar: Cause | null = sent || other?.kind === 'failed' || other?.kind === 'offline' ? other : (standby ?? other);
  const shown = !mine || bar?.kind === 'offline' || bar?.kind === 'failed';
  return { bar: shown ? bar : null, behind };
}

/** The bar of a task that waits because a Mac is on Standby, which its agent's status says. */
function useStandbyCause(t: TaskDetail | undefined): Cause | null {
  const here = useDevices().rows.find((r) => r.here)?.node?.id ?? null;
  const names = useHoldNames();
  // Helpers too, which useAgents leaves out.
  const hold = useRead('agents.list', {}).data?.agents.find((a) => a.key === (t?.acting ?? t?.to))?.status?.standby;
  if (!hold || !t || t.state !== 'queued' || hold.task !== t.id) return null;
  const wait = standbyOf(hold, { here, device: names.device });
  return { kind: 'standby', says: wait.subject, reason: wait.reason, act: wait.start ? 'start' : null, mode: wait.change };
}

export function CauseBar({ t, bar }: { t: TaskDetail; bar: Cause }) {
  const Mark = MARK[bar.kind];
  return (
    <Bar
      tone="wait"
      mark={<Mark size={16} className="text-warning-text" aria-label="Waiting" />}
      buttons={
        (bar.act || bar.mode) && (
          <>
            {bar.act && <Act t={t} act={bar.act} primary={!bar.mode} />}
            {bar.mode && (
              <ModeMenu
                trigger={
                  <Button variant="primary" size="sm" icon={<ArrowLeftRight />}>
                    Change mode
                  </Button>
                }
              />
            )}
          </>
        )
      }
    >
      <BarWords subject={bar.says} reason={bar.reason ?? bar.resets ?? null} />
    </Bar>
  );
}

function Act({ t, act, primary }: { t: TaskDetail; act: NonNullable<Cause['act']>; primary: boolean }) {
  const at = useTaskPlace(t);
  const agent = t.acting ?? t.to;
  const force = useWrite('agent.force_start', agent);
  const lost = useLost();
  switch (act) {
    case 'start':
      return <StartNow task={t} primary={primary} />;
    case 'force':
      return (
        <Button variant="primary" size="sm" icon={<Play />} busy={force.isPending} disabled={lost} onClick={() => force.mutate({ agent })}>
          Start now
        </Button>
      );
    case 'device':
      return at ? (
        <MoveMenu
          task={t.id}
          place={at.place}
          runOn={at.runOn}
          trigger={
            <Button variant="primary" size="sm" icon={<ArrowLeftRight />} disabled={at.runOn.moving}>
              Change device
            </Button>
          }
        />
      ) : null;
    case 'account':
      return <ChangeAccount agent={agent} />;
    case 'accounts':
      return (
        <Button variant="primary" size="sm" icon={<KeyRound />} onClick={() => openSettings({ section: 'accounts' })}>
          Accounts
        </Button>
      );
  }
}
