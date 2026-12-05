import { ChevronRight, Play, RotateCw } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import type { ShellDaemon } from '@handline/app-core';
import { shell } from '#src/shell.ts';
import { Spinner } from '#src/ui/Loading.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Disclosure } from '#src/ui/Disclosure.tsx';
import { failureLine } from '#src/connection/failure.ts';
import { ModalFrame, StandingModal } from '#src/ui/modal.tsx';

/** The desktop app's daemon, as its shell says it; null outside the shell. While `reloadWhenUp`, the page loads again once the daemon
 * turns running, so a window left on a failure or a start comes up by itself; with `staleWhenRunning` (a failure the page was handed
 * at load) also when the first word is already running. */
export function useShellDaemon({ reloadWhenUp, staleWhenRunning }: { reloadWhenUp: boolean; staleWhenRunning: boolean }) {
  const [daemon, setDaemon] = useState<ShellDaemon | null>(null);
  useEffect(() => shell()?.onDaemon?.(setDaemon), []);
  const was = useRef<string | null>(null);
  const state = daemon?.state ?? null;
  useEffect(() => {
    const before = was.current;
    was.current = state;
    if (state !== 'running' || before === 'running') return;
    if ((reloadWhenUp && before !== null) || (staleWhenRunning && before === null)) location.reload();
  }, [state, reloadWhenUp, staleWhenRunning]);
  return daemon;
}

/** In place of the app when it will not connect: while still trying, what it does with a spinner; else why, in the app's alert,
 * with Try again when the desktop app can start its daemon or pair again. */
export function Stopped({
  text,
  daemon,
  waiting = false,
  onRetry,
}: {
  text: string;
  daemon: ShellDaemon | null;
  waiting?: boolean;
  onRetry?: () => void;
}) {
  const failed = daemon?.state === 'failed';
  if (waiting && !failed)
    return (
      <p role="status" className="flex items-center gap-2 rounded-lg border border-border bg-bg px-4 py-3 text-sm text-muted shadow-sm">
        <Spinner />
        {text}
      </p>
    );
  const start = daemon?.canStart ? () => void shell()?.startDaemon?.() : undefined;
  const retry = failed ? start : onRetry;
  return (
    <StandingModal>
      <ModalFrame
        title={failed ? 'Handline could not start' : 'Not connected'}
        description={failed ? failureLine(daemon.reason) : "This window can't reach Handline."}
        size="sm"
        footer={
          retry && (
            <Button variant="primary" icon={failed ? <Play /> : <RotateCw />} autoFocus onClick={retry}>
              Try again
            </Button>
          )
        }
      >
        <Details text={failed && daemon.reason ? daemon.reason : text} />
      </ModalFrame>
    </StandingModal>
  );
}

/** Why, closed at first: the cause is the daemon's own words, for whoever wants them. */
function Details({ text }: { text: string }) {
  if (!text) return null;
  return (
    <Disclosure
      className="flex items-center gap-1 text-left text-xs text-muted hover:text-fg"
      summary={(open) => (
        <>
          Details
          <ChevronRight size={14} className={`transition-transform ${open ? 'rotate-90' : ''}`} />
        </>
      )}
    >
      <p className="mt-1 font-mono text-xs break-words text-muted select-text">{text}</p>
    </Disclosure>
  );
}
