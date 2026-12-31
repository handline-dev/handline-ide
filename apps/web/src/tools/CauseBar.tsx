// What holds a task, on its own page: the cause in one line and the button that gets past it, in the chat's bar.
import { useTaskBar, useTaskPlace, useWrite } from '@handline/app-data';
import type { TaskDetail } from '@handline/client';
import { ArrowLeftRight, Clock, CloudOff, Gauge, Hourglass, KeyRound, Play } from 'lucide-react';
import { ChangeAccount } from '#src/chat/agent/SwitchPick.tsx';
import { useLost } from '#src/connection/lost.ts';
import { openSettings } from '#src/settings/open.ts';
import { MoveMenu } from '#src/tools/RunsOn.tsx';
import { StartNow } from '#src/tools/StartNow.tsx';
import { Bar, BarWords } from '#src/ui/Bar.tsx';
import { Button } from '#src/ui/Button.tsx';

type Cause = NonNullable<ReturnType<typeof useTaskBar>['bar']>;

const MARK = { busy: Hourglass, offline: CloudOff, limit: Gauge, failed: Clock } as const;

/** The bar of `t` as its page shows it, and the task it waits behind. On the reader's own turn (`mine`) only a device that is offline
 *  or did not start it is worth a bar. */
export function useCause(t: TaskDetail | undefined, mine: boolean) {
  const { bar, behind } = useTaskBar(t);
  const shown = !mine || bar?.kind === 'offline' || bar?.kind === 'failed';
  return { bar: shown ? bar : null, behind };
}

export function CauseBar({ t, bar }: { t: TaskDetail; bar: Cause }) {
  const Mark = MARK[bar.kind];
  return (
    <Bar
      tone="wait"
      mark={<Mark size={16} className="text-warning-text" aria-label="Waiting" />}
      buttons={bar.act && <Act t={t} act={bar.act} />}
    >
      <BarWords subject={bar.says} reason={bar.reason ?? bar.resets ?? null} />
    </Bar>
  );
}

function Act({ t, act }: { t: TaskDetail; act: NonNullable<Cause['act']> }) {
  const at = useTaskPlace(t);
  const agent = t.acting ?? t.to;
  const force = useWrite('agent.force_start', agent);
  const lost = useLost();
  switch (act) {
    case 'start':
      return <StartNow task={t} primary />;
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
