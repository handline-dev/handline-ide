// A task's asks in its Requests row, each a bordered line under the title: another ask's words, and the run it holds (its command with
// Deny and Allow while it waits, Running and Stop while it runs, how it ended once it has).
import { span, runCommand, runOutcome } from '@handline/app-core/shared';
import type { Proposal } from '@handline/client';
import { SquareArrowOutUpRight, SquareTerminal } from 'lucide-react';
import type { ReactNode } from 'react';
import { RunMark } from '#src/chat/RunMark.tsx';
import { StopRun } from '#src/chat/CommandBlock.tsx';
import { ProposalAnswers } from '#src/requests/TurnQuick.tsx';
import { taskOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { Button } from '#src/ui/Button.tsx';
import { STATE } from '#src/ui/taskLook.tsx';

const Hand = STATE.waiting.icon;

/** The Your turn hand, in its own colour: the same mark as the task's Your turn chip. */
const YourTurn = () => <Hand size={14} aria-label="Your turn" className="shrink-0 text-waiting" />;

function Sub({ children }: { children: ReactNode }) {
  return <div className="flex min-h-9 min-w-0 items-center gap-2 rounded-md border border-border px-2 py-1 text-sm">{children}</div>;
}

/** Another ask on the task, beside its run: its first line. */
export function AskLine({ text }: { text: ReactNode }) {
  return (
    <Sub>
      <YourTurn />
      <span className="min-w-0 flex-1 truncate text-fg">{text}</span>
    </Sub>
  );
}

/** How the run's end reads on the row: "Ran · 6m", "Failed · exit 70". */
function endWord(p: Proposal): string {
  const r = p.run;
  if (r?.state === 'done') return r.started && r.ended ? `Ran · ${span(Date.parse(r.ended) - Date.parse(r.started))}` : 'Ran';
  if (r?.state === 'failed') return r.exit !== undefined ? `Failed · exit ${r.exit}` : 'Failed';
  return runOutcome(p)?.word ?? '';
}

export function RunLine({ p, task }: { p: Proposal; task: number }) {
  const command = runCommand(p);
  const end = runOutcome(p);
  const open = useOpenable(taskOf(task));
  const code = (
    <code className="min-w-0 flex-1 truncate font-mono text-xs text-muted" title={command}>
      {command}
    </code>
  );
  if (!end)
    return (
      <Sub>
        <YourTurn />
        <SquareTerminal size={14} aria-hidden className="shrink-0 text-muted" />
        {code}
        <span className="flex shrink-0 items-center gap-2">
          <ProposalAnswers id={p.id} />
        </span>
      </Sub>
    );
  const running = end.mark === 'running';
  return (
    <Sub>
      <RunMark mark={end.mark} />
      <span title={end.why} className={`shrink-0 ${end.mark === 'fail' ? 'text-danger' : 'text-muted'}`}>
        {endWord(p)}
      </span>
      {code}
      {running && p.run?.terminal && <StopRun terminal={p.run.terminal} proposal={p.id} />}
      {end.mark === 'fail' && (
        <Button size="sm" icon={<SquareArrowOutUpRight />} {...open}>
          Open
        </Button>
      )}
    </Sub>
  );
}
