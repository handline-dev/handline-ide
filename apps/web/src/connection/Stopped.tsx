import { ChevronRight, Download, LogOut, Play, RotateCw } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import type { ShellCluster, ShellDaemon, ShellUpdate } from '@handline/app-core/shared';
import { shell } from '#src/shell.ts';
import { Spinner } from '#src/ui/Loading.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Disclosure } from '#src/ui/Disclosure.tsx';
import { failureOf, updateStep } from '#src/connection/failure.ts';
import { useShellUpdate } from '#src/sidebar/UpdateButton.tsx';
import { leaveCluster as leave } from '#src/connection/join.tsx';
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
 * with Try again when the desktop app can start its daemon or pair again, or Update when only a newer version can open the data. */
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
  const [looked, setLooked] = useState<Looked>(null);
  const u = useShellUpdate();
  const failed = daemon?.state === 'failed';
  if (waiting && !failed)
    return (
      <p role="status" className="flex items-center gap-2 rounded-lg border border-border bg-bg px-4 py-3 text-sm text-muted shadow-sm">
        <Spinner />
        {text}
      </p>
    );
  const said = failed ? failureOf(daemon.reason) : { newer: false, title: "Can't connect", line: "This window can't reach Handline." };
  const start = daemon?.canStart ? () => void shell()?.startDaemon?.() : undefined;
  const retry = failed ? start : onRetry;
  return (
    <StandingModal>
      <ModalFrame
        title={said.title}
        description={(updateStep(u) === 'look' && looked && LOOKED[looked]) || said.line}
        size="sm"
        footer={
          said.newer ? (
            <UpdateNow u={u} onLooked={setLooked} />
          ) : retry ? (
            <Button variant="primary" icon={failed ? <Play /> : <RotateCw />} autoFocus onClick={retry}>
              Try again
            </Button>
          ) : (
            <WayOut u={u} onLooked={setLooked} />
          )
        }
      >
        <Details text={failed && daemon.reason ? daemon.reason : text} />
      </ModalFrame>
    </StandingModal>
  );
}

type Looked = 'none' | 'failed' | null;
// Said in place of the line while no update is offered.
const LOOKED = { none: 'No newer version is available yet.', failed: "Couldn't check for updates." };

/** The app's own update, as the update notice runs it: it looks for a newer version when none is offered yet, then installs it and
 * restarts, turning until then; `onLooked` says a look that found none or failed. */
function UpdateNow({ u, onLooked }: { u: ShellUpdate | null; onLooked: (l: Looked) => void }) {
  const [looking, setLooking] = useState(false);
  const step = updateStep(u);
  const act = (what: 'restart' | 'retry') =>
    void shell()
      ?.updateAct?.(what)
      .catch(() => onLooked('failed'));
  const look = async () => {
    const r = await shell()?.checkUpdate?.();
    // A build with no release to read (a checkout) says nothing; one installing shows its progress.
    const found = r?.ok ? r.found : 'failed';
    onLooked(found === 'none' || found === 'failed' ? found : null);
  };
  const press = () => {
    if (step === 'install' || step === 'retry') return act(step === 'install' ? 'restart' : 'retry');
    onLooked(null);
    setLooking(true);
    void look()
      .catch(() => onLooked('failed'))
      .finally(() => setLooking(false));
  };
  return (
    <Button variant="primary" icon={<Download />} autoFocus busy={looking || step === 'wait'} onClick={press}>
      Update
    </Button>
  );
}

/** Nothing to try again: Leave when this Mac's board is a cluster it joined, and Update. */
function WayOut({ u, onLooked }: { u: ShellUpdate | null; onLooked: (l: Looked) => void }) {
  const [own, setOwn] = useState<ShellCluster | null>(null);
  useEffect(() => shell()?.onClusters?.((list) => setOwn(list.find((c) => c.id === '') ?? null)), []);
  return (
    <>
      {own && (
        <Button icon={<LogOut />} onClick={() => void leave('', own.name)}>
          Leave {own.name}
        </Button>
      )}
      <UpdateNow u={u} onLooked={onLooked} />
    </>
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
