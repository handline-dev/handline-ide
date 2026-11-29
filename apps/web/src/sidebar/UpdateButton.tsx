// The desktop shell's update, its own place in the status bar: a newer version with what it changes and Update, its progress, Try again after a failure.
import type { ShellUpdate } from '@handline/app-core';
import { LoaderCircle, RotateCw } from 'lucide-react';
import { useEffect, useState, type RefObject } from 'react';
import { Popover } from '#src/ui/Popover.tsx';
import { shell } from '#src/shell.ts';

/** The shell's update, null in a plain browser or while there is none. */
export function useShellUpdate(): ShellUpdate | null {
  const [u, setU] = useState<ShellUpdate | null>(null);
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
      : 'Update';
  return (
    <div className="flex flex-col gap-2 px-2">
      <p className="font-medium text-fg">Handline {u.version}</p>
      {u.notes.length > 0 && (
        <ul className="max-h-48 list-disc overflow-y-auto pl-4 text-muted">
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
        {busy && <LoaderCircle size={12} className="animate-spin motion-reduce:animate-none" />}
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
          className="shrink-0 rounded-md bg-accent px-2 py-0.5 text-xs text-accent-fg hover:opacity-90"
        >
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

/** Nothing while there is no update; else a mark in the status bar (accent once ready) that opens the update's line. */
export function UpdateButton({ bar }: { bar: RefObject<HTMLElement | null> }) {
  const u = useShellUpdate();
  const [open, setOpen] = useState(false);
  if (!u) return null;
  const ready = updateReady(u);
  const busy = u.phase === 'preparing';
  return (
    <Popover
      side="top"
      align="end"
      corner={bar}
      open={open}
      onOpenChange={setOpen}
      trigger={
        <button type="button" className={`flex items-center gap-1 ${ready ? 'text-accent' : ''}`} aria-label="Handline update">
          {busy ? <LoaderCircle size={14} className="animate-spin motion-reduce:animate-none" /> : <RotateCw size={14} />}
          {busy ? <span>Updating</span> : (ready || !!u.version) && <span>Update</span>}
        </button>
      }
    >
      <div className="-mx-2 w-80">
        <UpdateRow u={u} />
      </div>
    </Popover>
  );
}
