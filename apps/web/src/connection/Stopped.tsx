import { ChevronRight, Download, House, Link, Play, RotateCw } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import type { ShellDaemon, ShellUpdate } from '@handline/app-core/shared';
import { shell } from '#src/shell.ts';
import { Refused } from '#src/ui/toastFailed.ts';
import { useShellDaemonValue } from '#src/shell-values.ts';
import { Spinner } from '#src/ui/Loading.tsx';
import { Button, useAction } from '#src/ui/Button.tsx';
import { Disclosure } from '#src/ui/Disclosure.tsx';
import { failureOf, updateStep } from '#src/connection/failure.ts';
import { useShellUpdate } from '#src/sidebar/UpdateButton.tsx';
import { ModalFrame, StandingModal } from '#src/ui/modal.tsx';
import { removedBy, removedTitle } from '#src/connection/removed.ts';
import { joinWithLink } from '#src/connection/join.tsx';

/** The desktop app's daemon, as its shell says it; null outside the shell. While `reloadWhenUp`, the page loads again once the daemon
 * turns running, so a window left on a failure or a start comes up by itself; with `staleWhenRunning` (a failure the page was handed
 * at load) also when the first word is already running. */
export function useShellDaemon({ reloadWhenUp, staleWhenRunning }: { reloadWhenUp: boolean; staleWhenRunning: boolean }) {
  const daemon = useShellDaemonValue();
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
  removed = false,
  cluster = '',
  who,
  when,
  onJoin,
  onRetry,
}: {
  text: string;
  daemon: ShellDaemon | null;
  waiting?: boolean;
  /** The cluster this Mac joined removed it. */
  removed?: boolean;
  /** The removed cluster's name, and, only when the refusal carries them, who removed this Mac and when. */
  cluster?: string;
  who?: string;
  when?: string;
  /** A browser board has no cluster of its own to go back to: its one action is to pair again, by a link. */
  onJoin?: () => void;
  onRetry?: () => void;
}) {
  const [looked, setLooked] = useState<Looked>(null);
  const u = useShellUpdate();
  const failed = daemon?.state === 'failed';
  const stopped = daemon?.state === 'stopped';
  // A stopped service starts only by a press: nothing is coming to wait for.
  if (waiting && !failed && !stopped)
    return (
      <p role="status" className="flex items-center gap-2 rounded-lg border border-border bg-bg px-4 py-3 text-sm text-muted shadow-sm">
        <Spinner />
        {text}
      </p>
    );
  if (removed && !failed) return <Removed cluster={cluster} who={who} when={when} onJoin={onJoin} />;
  const said = failed
    ? failureOf(daemon.reason)
    : stopped
      ? { newer: false, title: 'Handline stopped', line: '' }
      : { newer: false, title: "Can't connect", line: 'Not connected' };
  const start = daemon?.canStart ? () => void shell()?.startDaemon?.() : undefined;
  const retry = failed || stopped ? start : onRetry;
  const updateFailed = looked === 'failed' || updateStep(u) === 'retry';
  return (
    <StandingModal>
      <ModalFrame
        title={said.title}
        description={(updateStep(u) === 'look' && looked === 'none' && NONE_NEWER) || said.line}
        error={updateFailed ? { line: "The update didn't download." } : null} // copy-ok: the agreed design's sentence
        size="sm"
        footer={
          said.newer ? (
            <UpdateNow u={u} looked={looked} onLooked={setLooked} />
          ) : retry ? (
            <Button variant="primary" icon={failed || stopped ? <Play /> : <RotateCw />} autoFocus onClick={retry}>
              {stopped ? 'Start' : 'Try again'}
            </Button>
          ) : (
            <UpdateNow u={u} looked={looked} onLooked={setLooked} />
          )
        }
      >
        {!said.newer && <Details text={failed || stopped ? daemon.reason : text} />}
      </ModalFrame>
    </StandingModal>
  );
}

/** The cluster this Mac joined removed it, for good: back to its own board, by leaving that cluster (nothing is left to lose, so it does
 * not ask), or on to another cluster by a link. There is no Try again. */
function Removed({ cluster, who, when, onJoin }: { cluster: string; who?: string; when?: string; onJoin?: () => void }) {
  const leaving = useAction();
  const leaveIt = async () => {
    const r = await shell()?.leaveCluster?.('');
    if (r && !r.ok) throw new Refused(r.message);
  };
  return (
    <StandingModal>
      <ModalFrame
        title={removedTitle(cluster)}
        description={`${removedBy(who, when)}${onJoin ? 'Join again with a new link.' : 'Use it on its own, or join another cluster with a link.'}`} // copy-ok: a removal is explained in full sentences
        size="sm"
        footer={
          onJoin ? (
            <Button variant="primary" icon={<Link />} autoFocus onClick={onJoin}>
              Join with a link
            </Button>
          ) : (
            // Stacked: side by side, the two long names crowd each other.
            <div className="flex w-full flex-col gap-2 [&>*]:justify-center">
              <Button variant="primary" icon={<House />} autoFocus busy={leaving.busy} onClick={() => void leaving.go(leaveIt)}>
                Use this Mac on its own
              </Button>
              <Button icon={<Link />} disabled={leaving.busy} onClick={() => void joinWithLink()}>
                Join another cluster
              </Button>
            </div>
          )
        }
      />
    </StandingModal>
  );
}

type Looked = 'none' | 'failed' | null;
// Said in place of the line while no update is offered.
const NONE_NEWER = 'No newer version is out yet. Your data is safe; check again later.'; // copy-ok: the agreed design's sentence

/** The app's own update, as the update notice runs it: it looks for a newer version when none is offered yet, then installs it and
 * restarts, turning until then; `onLooked` says a look that found none or failed. */
function UpdateNow({ u, looked, onLooked }: { u: ShellUpdate | null; looked: Looked; onLooked: (l: Looked) => void }) {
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
  const busy = looking || step === 'wait';
  const again = looked === 'none' || looked === 'failed' || step === 'retry';
  const icon = busy ? <Spinner /> : again ? <RotateCw /> : <Download />;
  const label = busy ? 'Updating…' : looked === 'none' ? 'Check again' : again ? 'Try again' : 'Update';
  return (
    <div className="flex w-full [&>*]:flex-1 [&>*]:justify-center">
      <Button variant="primary" icon={icon} autoFocus disabled={busy} onClick={press}>
        {label}
      </Button>
    </div>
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
