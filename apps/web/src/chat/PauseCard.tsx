import { useAgents, useRead, useTask, useWrite } from '@handline/app-data';
import { Pause, Play } from 'lucide-react';
import { useState } from 'react';
import { Button } from '#src/ui/Button.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';

/** At the end of a chat whose agent has a task the pause holds: run just that one, or resume all new work. */
export function PauseCard({ agent }: { agent: string }) {
  const status = useAgents().data?.agents.find((a) => a.key === agent)?.status;
  const held = status?.reason === 'paused' ? (status.tasks[0] ?? null) : null;
  // Gone at the click once accepted, not when agents.list next changes.
  const [accepted, setAccepted] = useState<number | null>(null);
  if (held === null || held === accepted) return null;
  return <Card task={held} more={status!.tasks.length - 1} onAccepted={() => setAccepted(held)} />;
}

function Card({ task, more, onAccepted }: { task: number; more: number; onAccepted: () => void }) {
  const title = useTask(task).data?.title;
  const machine = useRead('daemon.status', {}).data?.paused?.machine?.name;
  const resume = useWrite('daemon.resume');
  const sendNow = useWrite('task.send_now');
  const [busy, setBusy] = useState<'one' | 'all' | null>(null);
  const act = (which: 'one' | 'all', run: () => Promise<unknown>, failed: string) => {
    setBusy(which);
    run()
      .then(onAccepted)
      .catch((e: unknown) => toastFailed(failed, e))
      .finally(() => setBusy(null));
  };
  return (
    <div className={`flex max-w-150 flex-col gap-3 rounded-lg border border-border p-3 text-sm ${busy ? 'pointer-events-none' : ''}`}>
      <div className="flex gap-2.5">
        <Pause size={16} className="mt-0.5 shrink-0 text-warning" />
        <div className="flex min-w-0 flex-col gap-0.5">
          <p className="text-fg">{machine ? `${machine} is paused, so this waits:` : 'New work is paused, so this waits:'}</p>
          <p className="truncate text-muted">
            T{task} {title}
            {more > 0 && ` and ${more} more`}
          </p>
        </div>
      </div>
      <div className="flex gap-2 pl-6">
        <Button
          icon={<Play />}
          busy={busy === 'one'}
          onClick={() => act('one', () => sendNow.mutateAsync({ task }), `T${task} did not start`)}
        >
          Run just this
        </Button>
        <Button busy={busy === 'all'} onClick={() => act('all', () => resume.mutateAsync({}), 'Did not resume')}>
          Resume all
        </Button>
      </div>
    </div>
  );
}
