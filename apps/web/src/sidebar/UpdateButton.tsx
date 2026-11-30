// The desktop shell's update, its own place in the status bar: a click opens a modal with what the newer version changes and Update, its
// progress, Try again after a failure.
import type { ShellUpdate } from '@handline/app-core';
import { CircleFadingArrowUp, LoaderCircle, RefreshCw, RotateCw } from 'lucide-react';
import { useEffect, useState } from 'react';
import { ModalFrame, openModal } from '#src/ui/modal.tsx';
import { shell } from '#src/shell.ts';

/** The shell's update, null in a plain browser or while there is none. `first` stands until the shell says. */
export function useShellUpdate(first: ShellUpdate | null = null): ShellUpdate | null {
  const [u, setU] = useState(first);
  useEffect(() => shell()?.onUpdate?.(setU), []);
  return u && u.phase !== 'idle' ? u : null;
}

export const updateReady = (u: ShellUpdate | null) => u?.phase === 'ready' || u?.phase === 'later';

/** The update in its popover. An offer (a version) says what it changes before anything is downloaded; its Update button stays, busy with
 *  the download's percent, until the app restarts. A build made under a running app has no version: Restart now. */
export function UpdateRow({ u }: { u: ShellUpdate }) {
  const act = (what: 'restart' | 'retry' | 'details') =>
    void shell()
      ?.updateAct?.(what)
      .catch(() => {});
  const ready = updateReady(u);
  if (!u.version) return <BuildRow u={u} act={act} ready={ready} />;
  const busy = u.phase === 'preparing';
  const failed = u.phase === 'failed';
  const label = busy
    ? u.step === 'Downloading'
      ? `Downloading ${Math.round(u.fraction * 100)}%`
      : u.step || 'Updating'
    : failed
      ? 'Try again'
      : u.downloaded
        ? 'Restart to update'
        : 'Update';
  return (
    <div className="flex flex-col gap-3">
      {u.notes.length > 0 && (
        <ul className="list-disc pl-4 text-muted">
          {u.notes.map((n) => (
            <li key={n}>{n}</li>
          ))}
        </ul>
      )}
      <p className="text-xs text-muted">Agents keep running during the update</p>
      {failed && (
        <p role="alert" className="text-xs text-danger">
          {u.reason}
        </p>
      )}
      <button
        type="button"
        disabled={busy}
        onClick={() => act(failed ? 'retry' : 'restart')}
        className="flex items-center justify-center gap-1.5 rounded-md bg-accent px-2 py-1 text-xs text-accent-fg enabled:hover:opacity-90 disabled:opacity-70"
      >
        {busy ? <LoaderCircle size={12} className="animate-spin motion-reduce:animate-none" /> : <RefreshCw size={12} />}
        <span className="tabular-nums">{label}</span>
      </button>
    </div>
  );
}

function BuildRow({ u, act, ready }: { u: ShellUpdate; act: (what: 'restart' | 'retry' | 'details') => void; ready: boolean }) {
  const line = ready
    ? 'A Handline update is ready.'
    : u.phase === 'failed'
      ? u.fix
        ? u.reason
        : `The update did not finish. ${u.reason}`
      : u.step || 'Preparing an update…';
  return (
    <div className="flex items-center gap-2 px-2">
      <RotateCw size={14} className={ready ? 'shrink-0 text-accent' : 'shrink-0 text-muted'} />
      <span className="min-w-0 flex-1 truncate">{line}</span>
      {(ready || u.phase === 'failed') && (
        <button
          type="button"
          onClick={() => act(ready ? 'restart' : 'retry')}
          className="flex shrink-0 items-center gap-1 rounded-md bg-accent px-2 py-0.5 text-xs text-accent-fg hover:opacity-90"
        >
          {u.fix !== 'move' && <RefreshCw size={12} />}
          {ready ? 'Restart now' : u.fix === 'move' ? 'Move' : 'Try again'}
        </button>
      )}
      {u.phase === 'failed' && !u.fix && (
        <button type="button" onClick={() => act('details')} className="shrink-0 text-xs text-muted hover:text-fg">
          Details
        </button>
      )}
    </div>
  );
}

/** The update in a modal, kept current while open. It starts from the button's update: an empty first render would close it at once. */
function UpdateModal({ first, close }: { first: ShellUpdate; close: () => void }) {
  const u = useShellUpdate(first);
  useEffect(() => {
    if (!u) close();
  }, [u, close]);
  if (!u) return null;
  return (
    <ModalFrame title={u.version ? `Handline ${u.version}` : 'Handline update'} size="lg" onClose={close}>
      <UpdateRow u={u} />
    </ModalFrame>
  );
}

/** Nothing while there is no update; else a mark in the status bar (accent once ready) that opens the update in a modal. */
export function UpdateButton() {
  const u = useShellUpdate();
  if (!u) return null;
  const ready = updateReady(u);
  const busy = u.phase === 'preparing';
  return (
    <button
      type="button"
      onClick={() => void openModal<void>((close) => <UpdateModal first={u} close={() => close()} />)}
      className={`flex items-center gap-1 ${ready ? 'text-accent' : ''}`}
      aria-label="Handline update"
    >
      {busy ? <LoaderCircle size={14} className="animate-spin motion-reduce:animate-none" /> : <CircleFadingArrowUp size={14} />}
      {busy ? <span>Updating</span> : (ready || !!u.version) && <span>{ready && u.downloaded ? 'Restart to update' : 'Update'}</span>}
    </button>
  );
}
