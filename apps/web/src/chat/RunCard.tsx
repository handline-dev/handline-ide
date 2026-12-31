// A command run on a person's OK, as one card: how it stands, Stop and Open terminal while it runs, its live terminal, then its output.
// The chat and the request's own page draw it the same.
import type { RunOutcome } from '@handline/app-core/shared';
import { AnimatePresence, motion } from 'framer-motion';
import { spring } from '#src/motion.ts';
import { RunMark } from '#src/chat/RunMark.tsx';
import { OpenTerminal, StopRun, useTerminalShown } from '#src/chat/CommandBlock.tsx';
import { InlinePane } from '#src/tools/TerminalTab.tsx';
import { ClampedCommand } from '#src/chat/ClampedCommand.tsx';
import { RunRows } from '#src/chat/RunRows.tsx';
import { CommandText } from '#src/ui/CommandText.tsx';
import { takesKeys } from '#src/chat/runAllowed.ts';
import { RunSecrets } from '#src/chat/RunSecrets.tsx';

export function RunCard({
  end,
  command,
  terminal,
  proposal,
  rows,
  folder,
  secrets,
}: {
  end: RunOutcome;
  command: string;
  terminal?: string;
  proposal: number;
  rows?: string;
  /** Given on the request's own page: the command and this folder line always show under the head, as the page reads whole. */
  folder?: string;
  secrets?: string[];
}) {
  const shown = useTerminalShown(terminal);
  const live = end.mark === 'running' && terminal;
  const inline = live && !shown; // a pane showing its terminal already shows the output
  const whole = folder !== undefined;
  const code = !inline && !whole;
  const said = [end.word, end.why].filter(Boolean).join(' · ');
  return (
    <div className="flex min-w-0 flex-col overflow-hidden rounded-xl border border-border text-sm">
      <span className={`flex min-h-9 min-w-0 items-center gap-2 py-1 pl-3 ${end.why ? 'pr-3' : 'pr-1.5'}`}>
        <RunMark mark={end.mark} />
        <span title={end.why ? said : end.title} className={`min-w-0 truncate text-fg ${code ? 'max-w-2/3' : ''}`}>
          {said}
        </span>
        {code && (
          <code className="min-w-0 flex-1 truncate font-mono text-xs text-muted" title={command}>
            {command}
          </code>
        )}
        {live && (
          <span className="ml-auto flex shrink-0 gap-1">
            <StopRun terminal={terminal} proposal={proposal} />
            <OpenTerminal terminal={terminal} />
          </span>
        )}
      </span>
      {whole ? (
        <div className="mx-3 mb-2">
          <CommandText text={command} folder={folder || undefined} />
        </div>
      ) : (
        inline && <ClampedCommand className="mx-3 mb-2 text-muted">{command}</ClampedCommand>
      )}
      <RunSecrets names={secrets} className="mx-3 mb-2" />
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
            <div className="flex h-40 min-w-0 flex-col border-t border-border">
              <InlinePane handle={terminal} takesKeys={takesKeys(proposal)} />
            </div>
          </motion.div>
        )}
      </AnimatePresence>
      {!live && <RunRows rows={rows} command={command} className="border-t border-border" />}
    </div>
  );
}
