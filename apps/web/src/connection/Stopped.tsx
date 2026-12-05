import { Play, RotateCw } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import type { ShellDaemon } from '@handline/app-core';
import { shell } from '#src/shell.ts';
import { Spinner } from '#src/ui/Loading.tsx';
import { Button } from '#src/ui/Button.tsx';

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

/** In place of the app when it will not connect: why, and Try again when the desktop app can start its daemon. */
/** `waiting`: it is still trying, so the words are not an error's. */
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
  return (
    <div role="alert" className="mx-auto flex max-w-sm flex-col gap-3 rounded-lg border border-border bg-bg px-4 py-3 text-sm shadow-sm">
      {failed && <h1 className="text-lg font-semibold text-fg">Handline could not start</h1>}
      {waiting && !failed ? (
        // Still trying: what it does now, with the spinner every wait in the app turns.
        <p className="flex items-center gap-2 text-muted">
          <Spinner />
          {text}
        </p>
      ) : (
        <p className="text-danger">{failed && daemon.reason ? daemon.reason : text}</p>
      )}
      {failed && daemon.canStart && (
        <Button variant="primary" icon={<Play />} className="w-fit" onClick={() => void shell()?.startDaemon?.()}>
          Try again
        </Button>
      )}
      {onRetry && !failed && (
        <Button variant="primary" icon={<RotateCw />} className="w-fit" onClick={onRetry}>
          Try again
        </Button>
      )}
    </div>
  );
}
