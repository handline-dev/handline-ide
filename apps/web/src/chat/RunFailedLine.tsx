// A command the person let an agent run that failed or was stopped: one line in the chat where it happened, its exit code on the line, and
// Show output when it printed anything.
import { agoOrDate, type RunOutcome } from '@handline/app-core/shared';
import type { Proposal } from '@handline/client';
import { CircleX, SquareTerminal } from 'lucide-react';
import { NoteLine } from '#src/chat/NoteLine.tsx';
import { RunRows } from '#src/chat/RunRows.tsx';
import { ModalFrame, openModal } from '#src/ui/modal.tsx';

const WORDS = 3; // how much of the command names the line

export function RunFailedLine({ p, end, at, command }: { p: Proposal; end: RunOutcome; at: string; command: string }) {
  const name = command.trim().split(/\s+/).slice(0, WORDS).join(' ');
  const exit = p.run?.exit;
  const rows = p.run?.output;
  // What the daemon knows stopped it, else the line the command ended on: that is what went wrong.
  const reason = end.why ?? rows?.trim().split('\n').at(-1)?.trim();
  const show = () =>
    void openModal((close) => (
      <ModalFrame title={name} onClose={() => close()}>
        <RunRows rows={rows} command={command} className="rounded-md bg-surface" />
      </ModalFrame>
    ));
  return (
    <NoteLine
      mark={<CircleX size={14} aria-hidden className="text-danger" />}
      title={`${name} ${end.word === 'Stopped' ? 'stopped' : 'failed'}`}
      words={[exit === undefined ? null : `exit ${exit}`, reason].filter(Boolean).join(' · ') || undefined}
      time={agoOrDate(at)}
      action={
        rows ? (
          <button
            type="button"
            onClick={show}
            className="flex cursor-pointer items-center gap-1 text-xs font-medium text-accent hover:underline"
          >
            <SquareTerminal size={12} aria-hidden />
            Show output
          </button>
        ) : undefined
      }
    />
  );
}
