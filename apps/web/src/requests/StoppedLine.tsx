// An agent the daemon has stopped trying to run while tasks wait on it: its row, and Restart for one or all of them.
import { tasksWait, useNameOf, usePending, useWrite } from '@handline/app-data';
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
import { uuid } from '#src/ui/uuid.ts';

type Stopped = NonNullable<RequestsViewRow['stopped_agent']>;

/** The row leaves the list as soon as the start begins, so the press's own wait is all there is to show. A start that fails brings the
 * row back with the same `since`, its button ready again. */
function useRestartStopped() {
  const restart = useWrite('session.restart', undefined, { inline: true });
  const pending = usePending('session.restart');
  const nameOf = useNameOf();
  const busy = (s: Stopped) => pending.some((w) => w.agent === s.agent);
  /** Restarts each agent once; those refused are told in one toast, whose Try again asks only them. */
  const run = async (agents: string[]): Promise<void> => {
    const results = await Promise.allSettled(agents.map((agent) => restart.mutateAsync({ agent, request_id: uuid() })));
    const refused = results.flatMap((r, i) => (r.status === 'rejected' ? [{ agent: agents[i], why: failureOf(r.reason).line }] : []));
    if (!refused.length) return;
    const said =
      agents.length === 1
        ? `Couldn't restart ${nameOf(refused[0].agent)}: ${refused[0].why}`
        : `${refused.length} of ${agents.length} did not restart: ${refused.map((x) => `${nameOf(x.agent)}: ${x.why}`).join('\n')}`; // copy-ok: the toast's line, as the agreed design says it
    const again = () => void run(refused.map((x) => x.agent));
    toast(said, { tone: 'warning', ms: null, action: { label: 'Try again', icon: <RotateCw />, run: again } });
  };
  return { busy, run: (agents: string[]) => void run(agents) };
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
  const { busy, run } = useRestartStopped();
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
        answers: <RestartButton label="Restart" busy={busy(stopped)} onPress={() => run([stopped.agent])} />,
      })}
      opens={chatOf(stopped.agent)}
      onOpen={onOpened}
    />
  );
}

const stoppedIn = (rows: PendingRequest[]): Stopped[] => rows.flatMap((p) => (p as RequestsViewRow).stopped_agent ?? []);

/** How many tasks wait on all of them. */
export const stoppedWaits = (rows: PendingRequest[]): number => stoppedIn(rows).reduce((n, s) => n + s.tasks.length, 0);

export function RestartAll({ rows }: { rows: PendingRequest[] }) {
  const { busy, run } = useRestartStopped();
  const stopped = stoppedIn(rows);
  const rest = stopped.filter((s) => !busy(s));
  return <RestartButton label="Restart all" busy={!rest.length} onPress={() => run(rest.map((s) => s.agent))} />;
}
