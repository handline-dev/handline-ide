// A command the person ran from the composer (`! cmd`): full width, its window live in the card while it runs, its end rows after.
import { runLine } from '@handline/app-core/shared';
import type { TranscriptItem } from '@handline/client';
import { AnimatePresence, motion } from 'framer-motion';
import { SquareTerminal } from 'lucide-react';
import { RUN_MARK as MARK, RUN_MARK_TONE as TONE } from '#src/chat/runMark.ts';
import { OpenTerminal, StopRun, useTerminalShown } from '#src/chat/CommandBlock.tsx';
import { useNow } from '@handline/app-react';
import { spring } from '#src/motion.ts';
import { InlinePane } from '#src/tools/TerminalTab.tsx';
import { ClampedCommand } from '#src/chat/ClampedCommand.tsx';
import { RunRows } from '#src/chat/RunRows.tsx';

type Run = NonNullable<TranscriptItem['runs']>[number];

/** `run`: the daemon's run of it, absent until the window opens; `output`: what an older terminal-typed command printed. */
export function BangCard({ command, run, output, dropped = 0 }: { command: string; run?: Run; output?: string; dropped?: number }) {
  const now = useNow(run?.state === 'running' ? 1000 : null);
  const live = run?.state === 'running' ? run.terminal : null;
  const shown = useTerminalShown(live);
  const inline = shown ? null : live; // a pane showing its terminal already shows the output
  const Mark = run ? MARK[run.state] : SquareTerminal;
  return (
    <div
      className={`flex w-full min-w-0 flex-col overflow-hidden rounded-xl border text-sm ${run?.state === 'failed' ? 'border-danger/50' : 'border-border'}`}
    >
      <span className="flex min-h-9 items-center gap-2 py-1 pr-1.5 pl-3">
        <Mark size={14} className={`shrink-0 ${run ? TONE[run.state] : 'text-muted'}`} />
        <ClampedCommand className="flex-1 text-fg">$ {command}</ClampedCommand>
        {run && (
          <span
            role="status"
            title={runLine(run, now).title ?? runLine(run, now).text}
            className="max-w-1/2 shrink-0 truncate text-xs text-muted"
          >
            {runLine(run, now).text}
          </span>
        )}
        {live && <StopRun terminal={live} />}
        {live && <OpenTerminal terminal={live} />}
        <span className="shrink-0 pr-1.5 text-xs text-muted">You ran</span>
      </span>
      <AnimatePresence initial={false}>
        {inline && (
          <motion.div
            key="term"
            initial={{ height: 0 }}
            animate={{ height: 'auto' }}
            exit={{ height: 0 }}
            transition={spring}
            className="overflow-hidden"
          >
            <div className="flex h-60 min-w-0 flex-col border-t border-border">
              <InlinePane handle={inline} />
            </div>
          </motion.div>
        )}
      </AnimatePresence>
      {!live && <RunRows rows={run?.output ?? output} command={command} className="border-t border-border" />}
      {dropped > 0 && (
        <div className="border-t border-border px-3 py-1 text-xs text-muted">
          {dropped} more {dropped === 1 ? 'line' : 'lines'} not kept
        </div>
      )}
    </div>
  );
}
