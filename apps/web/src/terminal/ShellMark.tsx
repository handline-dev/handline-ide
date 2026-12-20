// A shell tab's icon: the mark of the run its window was opened for, Ban once its shell ended, else the terminal.
import { Ban, SquareTerminal } from 'lucide-react';
import { RUN_MARK, RUN_MARK_TONE } from '#src/chat/runMark.ts';
import { shownRun, useShellEnd } from '#src/terminal/shellEnd.ts';

export function ShellMark({ handle }: { handle: string }) {
  const end = useShellEnd(handle);
  const run = shownRun(end);
  if (run) {
    const Mark = RUN_MARK[run.state];
    return <Mark size={14} className={RUN_MARK_TONE[run.state]} />;
  }
  return end?.closed ? <Ban size={14} /> : <SquareTerminal size={14} />;
}
