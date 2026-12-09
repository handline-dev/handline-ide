// The desktop shell's update, its own place in the status bar: a click opens a popover with the version, Skip this version and Update, its
// progress, Try again after a failure.
import type { ShellUpdate } from '@handline/app-core/shared';
import { ExternalLink, ChevronDown, Circle, CircleCheck, LoaderCircle, RefreshCw } from 'lucide-react';
import { useEffect, useState, type RefObject } from 'react';
import { Button } from '#src/ui/Button.tsx';
import { Popover } from '#src/ui/Popover.tsx';
import { shell } from '#src/shell.ts';
import { UpdateMark } from '#src/ui/UpdateMark.tsx';
import { toast } from '#src/ui/toast.tsx';
import { useMasterName } from '#src/connection/master.tsx';

/** The version a restart's toast was shown for, once per page. */
let toldUpdated = '';

/** The shell's update, null in a plain browser or while there is none. `first` stands until the shell says. */
export function useShellUpdate(first: ShellUpdate | null = null): ShellUpdate | null {
  const [u, setU] = useState(first);
  useEffect(() => shell()?.onUpdate?.(setU), []);
  const updated = u?.updated ?? '';
  useEffect(() => {
    if (!updated || updated === toldUpdated) return;
    toldUpdated = updated;
    toast(`Updated to ${updated}`);
  }, [updated]);
  return u && u.phase !== 'idle' ? u : null;
}

export const updateReady = (u: ShellUpdate | null) => u?.phase === 'ready' || u?.phase === 'later';

/** The update in its popover: the version it installs, that agents keep running, its notes behind a link, Skip this version and Update.
 *  Update stays, busy with the download's percent, until the app restarts. A build made under a running app has no version: Restart now. */
export function UpdateRow({ u }: { u: ShellUpdate }) {
  const [notes, setNotes] = useState(false);
  const master = useMasterName().name || 'the master';
  const act = (what: 'restart' | 'retry' | 'skip' | 'details') =>
    void shell()
      ?.updateAct?.(what)
      .catch(() => {});
  const ready = updateReady(u);
  if (!u.version) return <BuildRow u={u} act={act} ready={ready} />;
  const busy = u.phase === 'preparing';
  const failed = u.phase === 'failed';
  const label =
    busy && u.step === 'Downloading'
      ? `Downloading ${Math.round(u.fraction * 100)}%`
      : busy && u.chain === 'master'
        ? `Updating ${master}`
        : busy
          ? u.step || 'Updating'
          : failed
            ? 'Try again'
            : u.downloaded
              ? 'Restart to update'
              : 'Update';
  return (
    <div className="flex w-72 flex-col gap-2.5 p-1">
      <h2 className="text-base font-semibold">Update to {u.version}</h2>
      <p className="flex items-center gap-1.5 text-xs text-muted">
        <CircleCheck size={13} className="shrink-0" />
        Agents keep running through the update
      </p>
      {/* The release's own page when the source has one; else its notes open here. */}
      {u.page ? (
        <a
          href={u.page}
          target="_blank"
          rel="noreferrer"
          className="flex items-center gap-1 self-start text-xs text-accent hover:underline"
        >
          View release notes
          <ExternalLink size={12} />
        </a>
      ) : (
        u.notes.length > 0 && (
          <button type="button" onClick={() => setNotes((n) => !n)} className="flex items-center gap-1 self-start text-xs text-accent">
            {notes ? 'Hide release notes' : 'View release notes'}
            <ChevronDown size={12} className={notes ? 'rotate-180' : ''} />
          </button>
        )
      )}
      {notes && (
        <ul className="max-h-48 list-disc overflow-y-auto pl-4 text-xs text-muted">
          {u.notes.map((n) => (
            <li key={n}>{n}</li>
          ))}
        </ul>
      )}
      {u.chain && <ChainSteps at={u.chain} master={master} failed={failed} />}
      {failed && (
        <p role="alert" className="text-xs text-danger">
          {u.reason}
        </p>
      )}
      <div className="flex gap-1.5">
        {ready && (
          <Button size="sm" onClick={() => act('skip')}>
            Skip this version
          </Button>
        )}
        <Button
          size="sm"
          variant="primary"
          className="flex-1"
          busy={busy}
          icon={<RefreshCw />}
          onClick={() => act(failed ? 'retry' : 'restart')}
        >
          <span className="tabular-nums">{label}</span>
        </Button>
      </div>
    </div>
  );
}

/** The two steps of an update through the master, in order, the finished one checked. */
function ChainSteps({ at, master, failed }: { at: 'master' | 'mac'; master: string; failed: boolean }) {
  const steps = [
    { label: `Update ${master}`, done: at === 'mac', now: !failed && at === 'master' },
    { label: 'Update this Mac', done: false, now: !failed && at === 'mac' },
  ];
  return (
    <ol className="flex flex-col gap-1 text-xs">
      {steps.map((s) => (
        <li key={s.label} className={`flex items-center gap-1.5 ${s.now ? 'text-fg' : 'text-muted'}`}>
          {s.done ? (
            <CircleCheck size={13} />
          ) : s.now ? (
            <LoaderCircle size={13} className="animate-spin motion-reduce:animate-none" />
          ) : (
            <Circle size={13} />
          )}
          {s.label}
        </li>
      ))}
    </ol>
  );
}

/** What the bar says while an update is under way: the master's step by its name, this Mac's with the download's percent. */
function busyLabel(u: ShellUpdate, master: string): string {
  if (u.chain === 'master') return `Updating ${master}`;
  if (u.chain !== 'mac') return 'Updating';
  return u.step === 'Downloading' ? `Updating this Mac ${Math.round(u.fraction * 100)}%` : 'Updating this Mac';
}

function BuildRow({ u, act, ready }: { u: ShellUpdate; act: (what: 'restart' | 'retry' | 'skip' | 'details') => void; ready: boolean }) {
  const line = ready
    ? 'A Handline update is ready.'
    : u.phase === 'failed' && u.fix
      ? u.reason
      : u.phase === 'failed'
        ? `The update did not finish. ${u.reason}`
        : u.step || 'Preparing an update…';
  return (
    <div className="flex items-center gap-2 px-2">
      <UpdateMark className={ready ? 'text-accent' : 'text-muted'} />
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

/** Nothing while there is no update; else a mark in the status bar (accent once ready) that opens the update in a popover above it. */
export function UpdateButton({ bar }: { bar: RefObject<HTMLDivElement | null> }) {
  const u = useShellUpdate();
  const [open, setOpen] = useState(false);
  const master = useMasterName().name || 'the master';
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
          {busy ? <LoaderCircle size={14} className="animate-spin motion-reduce:animate-none" /> : <UpdateMark />}
          {busy ? (
            <span className="tabular-nums">{busyLabel(u, master)}</span>
          ) : (
            (ready || !!u.version) && <span>{ready && u.downloaded ? 'Restart to update' : 'Update'}</span>
          )}
        </button>
      }
    >
      {open && <UpdateRow u={u} />}
    </Popover>
  );
}
