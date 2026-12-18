// The desktop shell's update, its own place in the status bar: a click opens a popover with what changed, Skip this version and Update, its
// progress, Try again after a failure.
import type { ShellUpdate } from '@handline/app-core/shared';
import { Check, Circle, Crown, LoaderCircle, RefreshCw, TriangleAlert } from 'lucide-react';
import { useEffect, useState, type RefObject } from 'react';
import { Button } from '#src/ui/Button.tsx';
import { OutLink } from '#src/ui/OutLink.tsx';
import { Popover } from '#src/ui/Popover.tsx';
import { shell } from '#src/shell.ts';
import { UpdateMark } from '#src/ui/UpdateMark.tsx';
import { toast } from '#src/ui/toast.tsx';
import { useMasterName } from '#src/connection/master.tsx';
import { useShellUpdateValue } from '#src/shell-values.ts';
import { type ClusterUpdateStep, useClusterUpdateStep } from '#src/settings/data/devices.ts';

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

/** The update in its popover: that agents keep running, its changes on GitHub behind a link, Skip this version and Update. Update stays,
 *  filling with the whole update's percent under the version it installs, until the app restarts. A build made under a running app has no version: Restart now. */
export function UpdateRow({ u, share }: { u: ShellUpdate; share: number | undefined }) {
  const master = useMasterName().name;
  const cluster = useClusterUpdateStep();
  const { busy: acting, act } = useUpdateAct();
  const ready = updateReady(u);
  // An app outside Applications has one thing to do first: its row says so, with Move.
  if (!u.version || u.fix) return <BuildRow u={u} act={act} acting={acting} ready={ready} />;
  const busy = u.phase === 'preparing';
  const failed = u.phase === 'failed';
  const offer = u.downloaded ? 'Restart to update' : 'Update';
  const move = failed && u.fix === 'move';
  const label = busy ? wholeLabel({ cluster, share, alone: 'Updating' }) : move ? 'Move' : failed ? 'Try again' : offer;
  return (
    <div className="flex w-72 flex-col gap-2.5 p-1">
      <h2 className="text-base font-semibold">{ready ? 'Update ready' : busy ? `Updating to ${u.version}` : `Update to ${u.version}`}</h2>
      {failed ? (
        <p className="flex items-start gap-1.5 text-sm text-warning">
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
      {busy && cluster && cluster.machines.length > 1 ? (
        <MachineSteps machines={cluster.machines} own={ownShare(u)} />
      ) : (
        u.chain && <ChainSteps at={u.chain} master={master} failed={failed} />
      )}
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
          busy={busy || acting === 'restart' || acting === 'retry'}
          progress={busy ? share : undefined}
          icon={busy || move ? null : <RefreshCw />}
          onClick={() => act(failed ? 'retry' : 'restart')}
        >
          <span className="tabular-nums">{label}</span>
        </Button>
      </div>
    </div>
  );
}

/** The update's changes on GitHub; nothing when its source has no page. */
function WhatChanged({ page }: { page: string | undefined }) {
  if (!page) return null;
  return <OutLink href={page}>What changed</OutLink>;
}

/** How far the whole update is, 0 to 1: the cluster update's, else this Mac's own download; undefined while nothing says. */
export function useUpdateShare(u: ShellUpdate | null): number | undefined {
  const cluster = useClusterUpdateStep();
  if (u?.phase !== 'preparing') return undefined;
  if (cluster) return cluster.fraction;
  return u.chain ? undefined : ownShare(u);
}

/** How far this Mac's own app is with its update, 0 to 1; undefined while it does not download or install one. */
export function ownShare(u: ShellUpdate | null): number | undefined {
  if (u?.phase !== 'preparing') return undefined;
  return u.step === 'Downloading' ? u.fraction : u.step === 'Checking' || u.step === 'Restarting' ? 1 : undefined;
}

/** This Mac's share: the further of the daemon's count and its app's own, which is ahead of what it has told the daemon. */
export const furthest = (told: number | undefined, own: number | undefined): number | undefined =>
  told === undefined || own === undefined ? (told ?? own) : Math.max(told, own);

export const updatingLabel = (what: string, share: number | undefined) =>
  share === undefined ? what : `${what} ${Math.round(share * 100)}%`;

/** The whole update in words: the machines done of all and its percent, or `alone` and its percent when it takes one machine. */
function wholeLabel({ cluster, share, alone }: { cluster: ClusterUpdateStep | undefined; share: number | undefined; alone: string }) {
  if (!cluster || cluster.total < 2) return updatingLabel(alone, share);
  return updatingLabel(`Updating ${cluster.done}/${cluster.total} ·`, share ?? cluster.fraction);
}

interface Step {
  key: string;
  label: string;
  state: 'done' | 'now' | 'waiting';
  share?: number;
  /** The main computer, which goes first. */
  main?: boolean;
  /** Waits for the main computer to get there. */
  afterMain?: boolean;
}

const MACHINE_STEP = { arrived: 'done', moving: 'now', stuck: 'waiting' } as const;

/** Each machine of a cluster update with its own percent; `own` is this Mac's app's count. */
function MachineSteps({ machines, own }: { machines: ClusterUpdateStep['machines']; own: number | undefined }) {
  return (
    <Steps
      steps={machines.map((m) => ({
        key: m.id,
        label: m.here ? 'This Mac' : m.name,
        state: m.afterMain ? 'waiting' : MACHINE_STEP[m.state],
        share: m.here && m.state === 'moving' ? furthest(m.share, own) : m.share,
        main: m.main,
        afterMain: m.afterMain,
      }))}
    />
  );
}

/** The two steps of an update through the main computer, in order, the finished one checked. `master`: its name, '' when not known. */
function ChainSteps({ at, master, failed }: { at: 'master' | 'mac'; master: string; failed: boolean }) {
  const now = failed ? 'waiting' : 'now';
  return (
    <Steps
      steps={[
        { key: 'master', label: master || 'Main computer', state: at === 'mac' ? 'done' : now, main: !!master },
        { key: 'mac', label: 'This Mac', state: at === 'mac' ? now : 'waiting', afterMain: at === 'master' },
      ]}
    />
  );
}

function Steps({ steps }: { steps: Step[] }) {
  return (
    <ol className="flex flex-col gap-1 text-sm">
      {steps.map((s) => (
        <li key={s.key} className={`flex items-center gap-1.5 ${s.state === 'now' ? 'text-fg' : 'text-muted'}`}>
          {s.state === 'done' ? (
            <Check size={14} className="shrink-0" />
          ) : s.state === 'now' ? (
            <LoaderCircle size={14} className="shrink-0 animate-spin motion-reduce:animate-none" />
          ) : (
            <Circle size={14} className="shrink-0" />
          )}
          <span className={`min-w-0 truncate ${s.main ? '' : 'flex-1'}`}>{s.label}</span>
          {s.main && (
            <span className="flex flex-1 items-center gap-1 text-muted">
              <Crown size={14} className="shrink-0" aria-hidden />
              Main
            </span>
          )}
          {s.afterMain ? (
            <span className="shrink-0">After Main</span>
          ) : (
            s.share !== undefined && <span className="shrink-0 tabular-nums">{Math.round(s.share * 100)}%</span>
          )}
        </li>
      ))}
    </ol>
  );
}

/** What the bar calls an update of one machine: that machine. */
const aloneLabel = (u: ShellUpdate, master: string) =>
  u.chain === 'master' ? `Updating ${master}` : u.chain === 'mac' ? 'Updating this Mac' : 'Updating';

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

/** Nothing while there is no update; else a mark in the status bar (accent once ready) that opens the update in a popover above it. */
export function UpdateButton({ bar }: { bar: RefObject<HTMLDivElement | null> }) {
  const u = useShellUpdate();
  const [open, setOpen] = useState(false);
  const master = useMasterName().name || 'the main computer';
  const share = useUpdateShare(u);
  const cluster = useClusterUpdateStep();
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
            <span className="tabular-nums">{wholeLabel({ cluster, share, alone: aloneLabel(u, master) })}</span>
          ) : (
            (ready || !!u.version) && <span>{ready && u.downloaded ? 'Restart to update' : 'Update'}</span>
          )}
        </button>
      }
    >
      {open && <UpdateRow u={u} share={share} />}
    </Popover>
  );
}
