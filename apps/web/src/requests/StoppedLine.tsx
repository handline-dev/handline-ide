// An agent the daemon has stopped trying to run while tasks wait on it: its row, and Restart for one or all of them.
import { stoppedIn, tasksWait, useNameOf, useRestartStopped, type Stopped } from '@handline/app-data';
import type { PendingRequest, RequestsViewRow } from '@handline/client';
import { turnRow } from '@handline/app-core/requests';
import { agoOrDate } from '@handline/app-core/shared';
import { RotateCw } from 'lucide-react';
import { useLost } from '#src/connection/lost.ts';
import { chatOf } from '#src/layout/kinds.tsx';
import type { TurnLineProps } from '#src/requests/DeviceLines.tsx';
import { Line } from '#src/requests/Line.tsx';
import { ActivityIcon } from '#src/ui/activityIcon.tsx';
import { Button } from '#src/ui/Button.tsx';
import { toast } from '#src/ui/toast.tsx';
import { failureOf } from '#src/ui/toastFailed.ts';

/** Restart, with those that failed told in one toast. */
function useRestart() {
  const nameOf = useNameOf();
  return useRestartStopped(({ failed, asked, again }) => {
    const refused = failed.map((x) => ({ name: nameOf(x.agent), why: failureOf(x.error).line }));
    const said =
      asked === 1
        ? `Couldn't restart ${refused[0].name}: ${refused[0].why}`
        : `${refused.length} of ${asked} did not restart: ${refused.map((x) => `${x.name}: ${x.why}`).join('\n')}`; // copy-ok: the toast's line, as the agreed design says it
    toast(said, { tone: 'warning', ms: null, action: { label: 'Try again', icon: <RotateCw />, run: again } });
  });
}

function RestartButton({ label, busy, onPress }: { label: string; busy: boolean; onPress: () => void }) {
  const lost = useLost();
  return (
    <Button variant="primary" icon={<RotateCw />} busy={busy} disabled={lost} onClick={onPress}>
      {label}
    </Button>
  );
}

/** The row opens the agent's chat; Restart stands at its corner. */
export function StoppedLine({ p, stopped, full, peek, word, until, onOpened }: TurnLineProps & { stopped: Stopped }) {
  const { busy, run } = useRestart();
  return (
    <Line
      mark={!full || (p as RequestsViewRow).new === true}
      peek={peek}
      row={turnRow(p)}
      word={word}
      title={p.title}
      icon={<ActivityIcon act="error" />}
      meta={tasksWait(stopped.tasks.length)}
      {...(full && {
        lead: '',
        wait: until ?? agoOrDate(stopped.since),
        answers: <RestartButton label="Restart" busy={busy(stopped.agent)} onPress={() => run([stopped.agent])} />,
      })}
      opens={chatOf(stopped.agent)}
      onOpen={onOpened}
    />
  );
}

export function RestartAll({ rows }: { rows: PendingRequest[] }) {
  const { busy, run } = useRestart();
  const stopped = stoppedIn(rows);
  const rest = stopped.filter((s) => !busy(s.agent));
  return <RestartButton label="Restart all" busy={!rest.length} onPress={() => run(rest.map((s) => s.agent))} />;
}
