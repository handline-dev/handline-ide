// The desktop shell's update, its own place in the status bar: Restart to update once it is built, the step while it builds, Try again after a failure.
import type { ShellUpdate } from '@handline/app-core';
import { RotateCw } from 'lucide-react';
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

/** The update's line in its popover. */
export function UpdateRow({ u }: { u: ShellUpdate }) {
  const act = (what: 'restart' | 'retry' | 'details') =>
    void shell()
      ?.updateAct?.(what)
      .catch(() => {});
  const ready = updateReady(u);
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
  return (
    <Popover
      side="top"
      align="end"
      corner={bar}
      open={open}
      onOpenChange={setOpen}
      trigger={
        <button type="button" className={`flex items-center gap-1 ${ready ? 'text-accent' : ''}`} aria-label="Handline update">
          <RotateCw size={14} />
          {ready && <span>Update</span>}
        </button>
      }
    >
      <div className="-mx-2 w-80">
        <UpdateRow u={u} />
      </div>
    </Popover>
  );
}
