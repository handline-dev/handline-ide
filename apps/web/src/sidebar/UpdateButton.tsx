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
import { useShellUpdateValue } from '#src/shell-values.ts';
import { useClusterUpdateStep } from '#src/settings/data/devices.ts';

/** The version a restart's toast was shown for, once per page. */
let toldUpdated = '';
import { toastFailed } from '#src/ui/toastFailed.ts';

/** The shell's update, null in a plain browser or while there is none. `first` stands until the shell says. */
export function useShellUpdate(first: ShellUpdate | null = null): ShellUpdate | null {
  const u = useShellUpdateValue() ?? first;
  const updated = u?.updated ?? '';
  useEffect(() => {
    if (!updated || updated === toldUpdated) return;
    toldUpdated = updated;
    toast(`Updated to ${updated}`);
  }, [updated]);
  return u && u.phase !== 'idle' ? u : null;
}

export const updateReady = (u: ShellUpdate | null) => u?.phase === 'ready' || u?.phase === 'later';

type UpdateAct = 'restart' | 'retry' | 'skip' | 'details';

/** An update button's call to the shell: `busy` names the act while it runs, a refusal or failure is a toast. */
export function useUpdateAct() {
  const [busy, setBusy] = useState<UpdateAct | null>(null);
  const act = (what: UpdateAct) => {
    const call = shell()?.updateAct;
    if (!call) return;
    setBusy(what);
    void call(what)
      .then((r) => {
        if (!r.ok) toast(`Not done: ${r.message}`, { tone: 'warning' });
      })
      .catch((e: unknown) => toastFailed('Not done', e))
      .finally(() => setBusy(null));
  };
  return { busy, act };
}

/** A failed update says so once, as a toast, whether or not its popover is open. */
let toldReason: string | null = null;
function useFailedToast(u: ShellUpdate | null) {
  const reason = u?.phase === 'failed' ? u.reason : null;
  useEffect(() => {
    if (reason && reason !== toldReason) toast(`Update did not finish: ${reason}`, { tone: 'warning' });
    toldReason = reason;
  }, [reason]);
}

/** The update in its popover: the version it installs, that agents keep running, its notes behind a link, Skip this version and Update.
 *  Update stays, busy with the download's percent, until the app restarts. A build made under a running app has no version: Restart now. */
export function UpdateRow({ u }: { u: ShellUpdate }) {
  const [notes, setNotes] = useState(false);
  const master = useMasterName().name || 'the master';
  const { busy: acting, act } = useUpdateAct();
  const ready = updateReady(u);
  const cluster = useClusterUpdateStep();
  if (!u.version) return <BuildRow u={u} act={act} acting={acting} ready={ready} />;
  const busy = u.phase === 'preparing';
  const failed = u.phase === 'failed';
  const step = busy ? (cluster ?? chainStep(u.chain)) : undefined;
  const label = step
    ? `Updating ${step.done}/${step.total}`
    : busy && u.step === 'Downloading'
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
      <div className="flex gap-1.5">
        {ready && (
          <Button size="sm" busy={acting === 'skip'} onClick={() => act('skip')}>
            Skip this version
          </Button>
        )}
        <Button
          size="sm"
          variant="primary"
          className="flex-1"
          busy={busy || acting === 'restart' || acting === 'retry'}
          progress={step?.fraction}
          icon={<RefreshCw />}
          onClick={() => act(failed ? 'retry' : 'restart')}
        >
          <span className="tabular-nums">{label}</span>
        </Button>
      </div>
    </div>
  );
}

/** An update through the master counts its two machines: the master, then this Mac. */
function chainStep(at: ShellUpdate['chain']): { done: number; total: number; fraction: number } | undefined {
  const done = at === 'mac' ? 1 : 0;
  return at ? { done, total: 2, fraction: done / 2 } : undefined;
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

function BuildRow({ u, act, acting, ready }: { u: ShellUpdate; act: (what: UpdateAct) => void; acting: UpdateAct | null; ready: boolean }) {
  const line = ready
    ? 'Update ready'
    : u.phase === 'failed' && u.fix
      ? u.reason
      : u.phase === 'failed'
        ? `Update did not finish: ${u.reason}`
        : u.step || 'Preparing an update…';
  return (
    <div className="flex items-center gap-2 px-2">
      <UpdateMark className={ready ? 'text-accent' : 'text-muted'} />
      <span className="min-w-0 flex-1 truncate">{line}</span>
      {(ready || u.phase === 'failed') && (
        <Button
          size="sm"
          variant="primary"
          icon={u.fix === 'move' ? null : <RefreshCw />}
          busy={acting === 'restart' || acting === 'retry'}
          onClick={() => act(ready ? 'restart' : 'retry')}
        >
          {ready ? 'Restart now' : u.fix === 'move' ? 'Move' : 'Try again'}
        </Button>
      )}
      {u.phase === 'failed' && !u.fix && (
        <Button size="sm" variant="ghost" busy={acting === 'details'} onClick={() => act('details')}>
          Details
        </Button>
      )}
    </div>
  );
}

/** Nothing while there is no update; else a mark in the status bar (accent once ready) that opens the update in a popover above it. */
export function UpdateButton({ bar }: { bar: RefObject<HTMLDivElement | null> }) {
  const u = useShellUpdate();
  const [open, setOpen] = useState(false);
  const master = useMasterName().name || 'the master';
  useFailedToast(u);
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
