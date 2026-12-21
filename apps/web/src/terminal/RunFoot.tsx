// The line under a shell tab's output once its window was opened for a run or its shell ended: the run's mark and words, Stop while it
// runs; "Shell ended" with New shell once a plain shell exits.
import { runLine } from '@handline/app-core/shared';
import { useWrite } from '@handline/app-data';
import { useNow } from '@handline/app-react';
import { Ban, Plus } from 'lucide-react';
import { useContext } from 'react';
import { StopRun } from '#src/chat/CommandBlock.tsx';
import { RUN_MARK, RUN_MARK_TONE } from '#src/chat/runMark.ts';
import { TabRoute } from '#src/layout/openTab.tsx';
import { shellOf, withAgent } from '#src/layout/kinds.tsx';
import { shownRun, type ShellEnd } from '#src/terminal/shellEnd.ts';
import { Button } from '#src/ui/Button.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';

const LINE = 'flex min-h-8 shrink-0 items-center gap-2 border-t border-border px-2.5 text-xs text-muted';

/** `agent`: the agent whose worktree the shell is in, '' for a plain one: a new shell opens there too. */
export function RunFoot({ handle, agent, end }: { handle: string; agent: string; end: ShellEnd }) {
  const run = shownRun(end);
  const now = useNow(run?.state === 'running' ? 1000 : null);
  if (run) {
    const Mark = RUN_MARK[run.state];
    const seconds = run.ended_at ? Math.round((Date.parse(run.ended_at) - Date.parse(run.started_at)) / 1000) : undefined;
    const line = runLine({ ...run, seconds }, now);
    const text = run.state === 'failed' && run.exit !== undefined ? line.text.replace('Failed', `Failed · exit ${run.exit}`) : line.text;
    return (
      <div className={LINE}>
        <Mark size={12} className={`shrink-0 ${RUN_MARK_TONE[run.state]}`} />
        <span role="status" title={line.title} className="flex-1">
          {text}
        </span>
        {run.state === 'running' && <StopRun terminal={handle} proposal={run.proposal ?? undefined} />}
      </div>
    );
  }
  return end.closed ? <ShellEnded agent={agent} /> : null;
}

function ShellEnded({ agent }: { agent: string }) {
  const route = useContext(TabRoute);
  const open = useWrite('shell.open');
  const again = () =>
    void open
      .mutateAsync(agent ? { agent } : {})
      .then((r) => route?.(agent ? withAgent(shellOf(r.terminal), agent) : shellOf(r.terminal), { replace: true }))
      .catch((e: unknown) => toastFailed('The terminal did not open', e));
  return (
    <div className={LINE}>
      <Ban size={12} className="shrink-0" />
      <span role="status" className="flex-1">
        Shell ended
      </span>
      <Button variant="ghost" size="sm" icon={<Plus />} busy={open.isPending} onClick={again}>
        New shell
      </Button>
    </div>
  );
}
