// The desktop shell's update, its own place in the status bar: a click opens a popover with what changed, Skip this version and Update, its
// progress, Try again after a failure.
import type { ShellUpdate } from '@handline/app-core/shared';
import { Check, ChevronRight, RefreshCw, TriangleAlert } from 'lucide-react';
import { useEffect, useState, type RefObject } from 'react';
import { Button } from '#src/ui/Button.tsx';
import { OutLink } from '#src/ui/OutLink.tsx';
import { Popover } from '#src/ui/Popover.tsx';
import { openSettings } from '#src/settings/open.ts';
import { shell } from '#src/shell.ts';
import { UpdateRing } from '#src/ui/UpdateProgress.tsx';
import { UpdateMark } from '#src/ui/UpdateMark.tsx';
import { toast } from '#src/ui/toast.tsx';
import { useShellUpdateValue } from '#src/shell-values.ts';
import { useClusterUpdate } from '#src/settings/data/clusterUpdate.ts';
import { useOwnerUpdate } from '#src/settings/data/ownerUpdate.ts';
import { OwnerOfferPanel } from '#src/sidebar/OwnerOffer.tsx';
import { UpdateSteps, UpdateTitle } from '#src/sidebar/UpdateSteps.tsx';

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

/** The update in its popover: that agents keep running, its changes on GitHub behind a link, Skip this version and Update. While it updates,
 *  the version it installs alone: the machines' panel says how far. A build made under a running app has no version: Restart now. */
export function UpdateRow({ u }: { u: ShellUpdate }) {
  const { busy: acting, act } = useUpdateAct();
  const ready = updateReady(u);
  // An app outside Applications has one thing to do first: its row says so, with Move.
  if (!u.version || u.fix) return <BuildRow u={u} act={act} acting={acting} ready={ready} />;
  const busy = u.phase === 'preparing';
  const failed = u.phase === 'failed';
  const offer = u.downloaded ? 'Restart to update' : 'Update';
  const move = failed && u.fix === 'move';
  const label = move ? 'Move' : failed ? 'Try again' : offer;
  return (
    <div className="flex w-80 flex-col gap-2.5 p-1">
      <h2 className="text-base font-semibold">{ready ? 'Update ready' : busy ? `Updating to ${u.version}` : `Update to ${u.version}`}</h2>
      {failed ? (
        <p className="flex items-start gap-1.5 text-sm text-warning-text">
          <TriangleAlert size={14} className="mt-0.5 shrink-0" />
          {u.fix ? u.reason : `Did not finish: ${u.reason}`}
        </p>
      ) : (
        !busy && (
          <p className="flex items-center gap-1.5 text-sm text-muted">
            <Check size={14} className="shrink-0" />
            Agents keep running through the update
          </p>
        )
      )}
      {!busy && u.fix !== 'move' && <WhatChanged page={u.page} />}
      {!busy && (
        <div className="flex gap-1.5">
          {ready && (
            <Button busy={acting === 'skip'} onClick={() => act('skip')}>
              Skip this version
            </Button>
          )}
          {failed && u.fix !== 'move' && (
            <Button busy={acting === 'details'} onClick={() => act('details')}>
              Details
            </Button>
          )}
          <Button
            variant="primary"
            className="flex-1"
            busy={acting === 'restart' || acting === 'retry'}
            icon={move ? null : <RefreshCw />}
            onClick={() => act(failed ? 'retry' : 'restart')}
          >
            {label}
          </Button>
        </div>
      )}
    </div>
  );
}

/** The update's changes on GitHub; nothing when its source has no page. */
function WhatChanged({ page }: { page: string | undefined }) {
  if (!page) return null;
  return <OutLink href={page}>What changed</OutLink>;
}

/** Whether this Mac's own app has its download and is checking it or restarting on it. */
export const pastDownload = (u: ShellUpdate | null) =>
  u?.phase === 'preparing' && (u.step === 'Checking' || u.step === 'Restarting' || (ownShare(u) ?? 0) >= 1);

/** The same of another machine, from node.status. Its app says nothing while it restarts, and the daemon then keeps the furthest share. */
export const nodePastDownload = (n: { phase: string; fraction?: number } | null | undefined) =>
  n?.phase === 'installing' || (n?.fraction ?? 0) >= 1;

/** How far this Mac's own app is with its update, 0 to 1; undefined while it does not download or install one. */
export function ownShare(u: ShellUpdate | null): number | undefined {
  if (u?.phase !== 'preparing') return undefined;
  return u.step === 'Downloading' ? u.fraction : u.step === 'Checking' || u.step === 'Restarting' ? 1 : undefined;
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
      {ready && <WhatChanged page={u.page} />}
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

/** Nothing while there is no update; else a mark in the status bar (accent once ready) that opens the update in a popover above it. While
 *  machines of the person update, this Mac or another, it says the whole update: the machines done of all and its percent. While a press
 *  here reaches more than this Mac's own app does, that offer stands in place of it, except one that failed or has to move first. */
export function UpdateButton({ bar }: { bar: RefObject<HTMLDivElement | null> }) {
  const u = useShellUpdate();
  const step = useClusterUpdate();
  const owner = useOwnerUpdate(step);
  const [open, setOpen] = useState(false);
  const share = step ? step.fraction : ownShare(u);
  useFailedToast(u);
  const busy = u?.phase === 'preparing' || !!step;
  const offer = busy || u?.phase === 'failed' || u?.fix ? null : owner.offer;
  if (!u && !step && !offer) return null;
  const ready = updateReady(u) || !!offer;
  // A build with no version keeps its own line while it prepares: the machines' panel has no name for it.
  const buildAlone = !!u && !u.version && u.phase === 'preparing' && !step?.run;
  const offerWord = ready && !offer && u?.downloaded ? 'Restart to update' : 'Update';
  const words = !busy && (ready || !!u?.version) ? offerWord : null;
  return (
    <Popover
      side="top"
      align="end"
      corner={bar}
      open={open}
      onOpenChange={setOpen}
      trigger={
        <button
          type="button"
          className={`flex shrink-0 items-center gap-1 ${ready ? 'text-accent' : ''}`}
          title={words ?? 'Handline update'}
          aria-label={words ?? 'Handline update'}
        >
          {busy ? <UpdateRing share={share} /> : <UpdateMark />}
          {words && <span className="hidden @[38.5rem]:inline">{words}</span>}
        </button>
      }
    >
      {open &&
        (offer ? (
          <OwnerOfferPanel offer={offer} press={owner.press} />
        ) : u && (!step || buildAlone) ? (
          <UpdateRow u={u} />
        ) : (
          step && (
            <div className="flex w-80 flex-col gap-2.5 p-1">
              <UpdateTitle step={step} version={u?.version || step.version} />
              <UpdateSteps step={step} />
              <div className="flex items-center justify-between text-sm">
                <button
                  type="button"
                  className="flex items-center gap-1 text-accent hover:underline"
                  onClick={() => openSettings({ section: 'devices' })}
                >
                  Devices
                  <ChevronRight size={14} aria-hidden />
                </button>
                <WhatChanged page={u?.page} />
              </div>
            </div>
          )
        ))}
    </Popover>
  );
}
