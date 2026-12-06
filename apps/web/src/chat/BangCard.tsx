// A command the person ran from the composer (`! cmd`): full width, its window live in the card while it runs, its end rows after.
import { runLine } from '@handline/app-core';
import type { TranscriptItem } from '@handline/client';
import { AnimatePresence, motion } from 'framer-motion';
import { Ban, CircleCheck, CircleX, LoaderCircle, SquareTerminal } from 'lucide-react';
import type { ReactNode } from 'react';
import { OpenTerminal } from '#src/chat/CommandBlock.tsx';
import { useNow } from '#src/format/time.ts';
import { spring } from '#src/motion.ts';
import { InlinePane } from '#src/tools/TerminalTab.tsx';

type Run = NonNullable<TranscriptItem['runs']>[number];

const MARK = { running: LoaderCircle, done: CircleCheck, failed: CircleX, stopped: Ban } as const;
const TONE = {
  running: 'text-muted animate-spin motion-reduce:animate-none',
  done: 'text-success',
  failed: 'text-danger',
  stopped: 'text-muted',
} as const;

/** `run`: the daemon's run of it, absent until the window opens; `output`: what an older terminal-typed command printed. */
export function BangCard({ command, run, output, dropped = 0 }: { command: string; run?: Run; output?: string; dropped?: number }) {
  const now = useNow(run?.state === 'running' ? 1000 : null);
  const live = run?.state === 'running' ? run.terminal : null;
  const rows = dropEcho(run?.output ?? output, command);
  const Mark = run ? MARK[run.state] : SquareTerminal;
  return (
    <div className="flex w-full min-w-0 flex-col overflow-hidden rounded-xl border border-border text-sm">
      <span className="flex min-h-9 items-center gap-2 py-1 pr-1.5 pl-3">
        <Mark size={14} className={`shrink-0 ${run ? TONE[run.state] : 'text-muted'}`} />
        <code className="min-w-0 flex-1 font-mono text-xs [overflow-wrap:anywhere] whitespace-pre-wrap text-fg">$ {command}</code>
        {run && (
          <span role="status" className="shrink-0 text-xs text-muted">
            {runLine(run, now)}
          </span>
        )}
        {live && <OpenTerminal terminal={live} />}
        <span className="shrink-0 pr-1.5 text-xs text-muted">You ran</span>
      </span>
      {/* One slot: the window folds away before its end rows open, so the card never jumps taller at the end. */}
      <AnimatePresence initial={false} mode="wait">
        {live ? (
          <Slot key="term">
            <div className="flex h-60 min-w-0 flex-col border-t border-border">
              <InlinePane handle={live} />
            </div>
          </Slot>
        ) : (
          rows && (
            <Slot key="rows">
              <pre className="max-h-80 overflow-auto border-t border-border px-3 py-2 font-mono text-xs break-all whitespace-pre-wrap text-muted">
                {rows}
              </pre>
            </Slot>
          )
        )}
      </AnimatePresence>
      {dropped > 0 && (
        <div className="border-t border-border px-3 py-1 text-xs text-muted">
          {dropped} more {dropped === 1 ? 'line' : 'lines'} not kept
        </div>
      )}
    </div>
  );
}

/** The window's first row repeats the command the header already shows. */
const dropEcho = (rows: string | undefined, command: string) =>
  rows?.startsWith(`$ ${command}\n`) ? rows.slice(command.length + 3) || undefined : rows;

const Slot = ({ children }: { children: ReactNode }) => (
  <motion.div initial={{ height: 0 }} animate={{ height: 'auto' }} exit={{ height: 0 }} transition={spring} className="overflow-hidden">
    {children}
  </motion.div>
);
