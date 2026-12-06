// A command fence in a chat line (app-core commandOf) runs in a window of the agent's terminal host, opened as a tab beside the chat.
import { commandRisk, runLine } from '@handline/app-core';
import { useWrite } from '@handline/app-data';
import type { TranscriptItem } from '@handline/client';
import { Play, RotateCw, Square, SquareTerminal } from 'lucide-react';
import { createContext, useContext, useState } from 'react';
import { useNow } from '#src/format/time.ts';
import { shellOf } from '#src/layout/kinds.tsx';
import { ShownTabs, useOpenTab } from '#src/layout/openTab.tsx';
import { useOpensHere } from '#src/connection/clusters.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { Button } from '#src/ui/Button.tsx';
import { confirm } from '#src/ui/modal.tsx';
import { toast } from '#src/ui/toast.tsx';

type Run = NonNullable<TranscriptItem['runs']>[number];

const RUN_TONE: Record<string, string> = { failed: 'text-danger', done: 'text-success' };

/** Whose command fences a Markdown draws: the agent, the message (`<id>`) or reply item (`r<id>`) they are in, and their runs.
 * None outside a chat line: a fence there is plain code. */
export type CommandsOfValue = { agent: string; owner: string; runs?: Run[] } | null;
export const CommandsOf = createContext<CommandsOfValue>(null);

/** n: the fence's 0-based place among its text's code fences, or BANG_FROM and up for an inline `! ` span; its block is `${owner}:${n}`.
 * `inline` sits beside an inline span instead of under a fence. */
export function CommandRunBar({
  of,
  command,
  n,
  inline,
}: {
  of: NonNullable<CommandsOfValue>;
  command: string;
  n: number;
  inline?: boolean;
}) {
  const block = `${of.owner}:${n}`;
  const run = of.runs?.find((r) => r.block === block);
  const open = useWrite('shell.open', of.agent);
  // eslint-disable-next-line no-restricted-syntax -- the terminal is known only once shell.open answers, after the click
  const openTab = useOpenTab();
  const now = useNow(run?.state === 'running' ? 1000 : null);
  // From the click until the chat shows the new run (or the call fails): a second click would start it again.
  const [sent, setSent] = useState<string | null>(null);
  const waiting = sent !== null && (run?.started_at ?? '') === sent;
  const start = async () => {
    const risk = commandRisk(command);
    if (risk && !(await confirm({ title: 'Run this command?', message: risk, confirmText: 'Run it', danger: true }))) return;
    setSent(run?.started_at ?? '');
    let terminal: string;
    try {
      terminal = (await open.mutateAsync({ agent: of.agent, command, block })).terminal;
    } catch (e) {
      setSent(null);
      return toast(`It did not run: ${e instanceof Error ? e.message : String(e)}`, { tone: 'warning' });
    }
    openTab(shellOf(terminal), 'side');
  };
  const Wrap = inline ? 'span' : 'div';
  return (
    <Wrap className={`${inline ? 'ml-1 inline-flex align-middle' : 'flex px-2 pt-1 pb-0.5'} items-center gap-2 text-xs text-muted`}>
      {run && (
        <span role="status" className={RUN_TONE[run.state] ?? ''}>
          {runLine(run, now)}
        </span>
      )}
      <span className={`flex gap-1 ${inline ? '' : 'ml-auto'}`}>
        {run?.state === 'running' && !waiting ? (
          <OpenTerminal terminal={run.terminal} />
        ) : (
          <Button variant="ghost" size="sm" disabled={waiting} onClick={() => void start()}>
            {run ? <RotateCw size={14} /> : <Play size={14} />}
            {run ? 'Run again' : 'Run in terminal'}
          </Button>
        )}
      </span>
    </Wrap>
  );
}

/** Whether a pane shows this terminal now: a card then leaves its output to that pane. */
export function useTerminalShown(terminal?: string | null): boolean {
  const opens = useOpensHere(shellOf(terminal ?? ''));
  const shown = useContext(ShownTabs);
  const bare = shellOf(terminal ?? '');
  return !!terminal && (shown.has(opens) || shown.has(bare));
}

/** A running command's terminal, opened the app's way. */
export function OpenTerminal({ terminal }: { terminal: string }) {
  const shown = useTerminalShown(terminal);
  return (
    <Button variant="ghost" size="sm" {...useOpenable(shellOf(terminal))}>
      <SquareTerminal size={14} />
      {shown ? 'In pane' : 'Open terminal'}
    </Button>
  );
}

/** Stops a running command; busy from the click until the card drops it as the run ends. */
export function StopRun({ terminal, proposal, agent }: { terminal: string; proposal?: number; agent?: string }) {
  const closeShell = useWrite('shell.close', agent);
  const stopProposal = useWrite('proposal.stop');
  const [busy, setBusy] = useState(false);
  const stop = async () => {
    setBusy(true);
    try {
      if (proposal) await stopProposal.mutateAsync({ proposal });
      else await closeShell.mutateAsync({ terminal });
    } catch (e) {
      setBusy(false);
      toast(`It did not stop: ${e instanceof Error ? e.message : String(e)}`, { tone: 'warning' });
    }
  };
  return (
    <Button variant="ghost" size="sm" busy={busy} onClick={() => void stop()}>
      <Square size={12} className="fill-current" />
      Stop
    </Button>
  );
}
