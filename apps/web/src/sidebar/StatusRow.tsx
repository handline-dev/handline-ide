// The app's bottom bar: the status dot and this device (ClusterButton), the IDE | Town switch, Usage, keep-awake, Run · Pause · Off, the alerts' bell.
import { toastFailed } from '#src/ui/toastFailed.ts';
import { shownLeft, underUsedPct } from '@handline/app-core/usage';
import { useOutlook } from '@handline/app-data';
import { ArchiveX, Check, ChevronRight, Coffee, Gauge, TriangleAlert, Unplug } from 'lucide-react';
import { AlertsButton } from '#src/requests/AlertsButton.tsx';
import { UpdateButton, useShellUpdate } from '#src/sidebar/UpdateButton.tsx';
import { useRef, useState, type RefObject } from 'react';
import type { KeepAwake } from '#src/settings/data/machine.ts';
import { Popover } from '#src/ui/Popover.tsx';
import { LoadButton } from '#src/sidebar/LoadButton.tsx';
import { BackgroundButton } from '#src/sidebar/BackgroundButton.tsx';
import { ModeSwitch } from '#src/sidebar/ModeSwitch.tsx';
import { openSettings } from '#src/settings/open.ts';
import { useSetAsideUnseen } from '#src/settings/data/devices.ts';
import { useStatusRow, type Level } from '#src/sidebar/status.ts';
import { ClusterButton } from '#src/sidebar/ClusterButton.tsx';
import { useConnection, useSelected } from '@handline/app-react';
import { useMasterName } from '#src/connection/master.tsx';
import { useOpenable } from '#src/layout/openable.tsx';

const AWAKE: { mode: KeepAwake; label: string; line: string }[] = [
  { mode: 'off', label: 'Off', line: 'Sleeps as usual' },
  { mode: 'on', label: 'Always on', line: 'Awake while Handline runs' },
  { mode: 'working', label: 'While agents work', line: 'Awake while an agent works' },
];

/** What holds now, in one line: the daemon's word, or the mode alone from a daemon that does not say. */
const heldLine = (awake: KeepAwake, held: boolean | null): string =>
  awake === 'off'
    ? 'Not keeping it awake'
    : held === null
      ? ''
      : held
        ? 'Keeping it awake now'
        : awake === 'working'
          ? 'Not now · no agent working'
          : 'Not now · cannot stay awake';

const DOT: Record<Level, string> = { ok: 'bg-muted', held: 'bg-danger', down: 'bg-danger' };

export function StatusRow() {
  const s = useStatusRow();
  const outlook = useOutlook('7d').data;
  const unused = outlook ? underUsedPct(outlook) : null;
  const busy = s.pending !== null;
  const bar = useRef<HTMLDivElement>(null);
  const usage = useOpenable('usage');
  // What the bar read last is stale while the master is gone: the bar says only that.
  const gone = useMasterGone();
  const wait = s.accountWait;
  const warn = wait !== null || s.weekShort;
  if (gone)
    return (
      <div ref={bar} className="@container flex h-7 shrink-0 items-center gap-3 border-t border-border bg-surface px-3 text-xs text-muted">
        <MasterGone name={gone.name} />
        <span className="flex-1" />
        <UpdateButton bar={bar} />
        <AlertsButton bar={bar} />
      </div>
    );
  return (
    <div
      ref={bar}
      className={`@container flex h-7 shrink-0 items-center gap-3 border-t border-border bg-surface px-3 text-xs text-muted ${busy ? 'opacity-60' : ''}`}
    >
      <ClusterButton bar={bar} host={s.host} dot={DOT[s.level]} />
      <Reason level={s.level} text={s.text} kind={s.kind} machine={s.machine} />
      <ModeSwitch bar={bar} />
      <span className="min-w-0 flex-1 truncate">
        {/* Usage left the sidebar: this is its way in, so it shows before the week is read too. */}
        <button
          type="button"
          {...usage}
          title={wait ? wait.text : s.weekLeft === null ? undefined : `All accounts · Week ${shownLeft(s.weekLeft)}% left`}
          className={`flex items-center gap-1 tabular-nums hover:text-fg hover:underline ${warn ? 'text-warning' : ''}`}
        >
          <Gauge size={14} />
          {wait
            ? `Usage · ${wait.count === 1 ? '1 agent' : `${wait.count} agents`} waiting`
            : s.weekLeft === null
              ? 'Usage'
              : s.weekShort
                ? 'Usage · Runs out before reset'
                : unused !== null
                  ? `Usage · ${unused}% unused`
                  : 'Usage · On pace'}
        </button>
      </span>
      <SetAside />
      <BackgroundButton bar={bar} />
      <LoadButton bar={bar} />
      <KeepAwakeButton s={s} busy={busy} bar={bar} />
      <UpdateButton bar={bar} />
      <AlertsButton bar={bar} />
    </div>
  );
}

type Hold = ReturnType<typeof useStatusRow>['kind'];

/** What is wrong, in the daemon's words beside the dot; a click opens where it is fixed: the held machine's page for its CPU limit, else
 *  the devices. Agents waiting for an account are Usage's to say. */
function Reason({ level, text, kind, machine }: { level: Level; text: string; kind: Hold; machine: string | undefined }) {
  if (level === 'ok' || !text) return null;
  const Icon = level === 'down' ? Unplug : TriangleAlert;
  const body = (
    <>
      <Icon size={14} className="shrink-0 text-danger" />
      <span className="truncate">{text}</span>
    </>
  );
  const cls = 'flex min-w-0 max-w-xs shrink items-center gap-1.5 text-fg hover:underline';
  if (level === 'down')
    return (
      <span role="status" title={text} className={cls}>
        {body}
      </span>
    );
  const open = { onClick: () => openSettings({ section: 'devices', ...(kind === 'machine' && machine ? { device: machine } : {}) }) };
  return (
    <button type="button" title={text} {...open} className={cls}>
      {body}
      <ChevronRight size={14} className="shrink-0 text-muted" />
    </button>
  );
}

/** The master's name while the link to it is lost, else null; one Mac's daemon restart is ridden out, not said, and so is the lost link
 *  that is a step of an update through the master. */
function useMasterGone(): { name: string } | null {
  const conn = useConnection();
  const u = useShellUpdate();
  // A launch that never reached it is still connecting, opened on what it last read.
  const unreachable = useSelected((s) => s.unreachable);
  const lost = conn === 'reconnecting' || (conn !== 'open' && unreachable);
  const { name, several } = useMasterName();
  return lost && several && !(u?.chain && u.phase === 'preparing') ? { name } : null;
}

/** While the link to the master is lost: that it is. */
function MasterGone({ name }: { name: string }) {
  return (
    <span role="status" className="flex shrink-0 items-center gap-2">
      <Unplug size={14} className="text-danger" />
      <span className="text-fg">{name ? `Can't reach the master, ${name}` : "Can't reach the master"}</span>
    </span>
  );
}

/** A board set aside, until its note in Settings > Devices was seen: a click opens it there. */
function SetAside() {
  const a = useSetAsideUnseen();
  if (!a) return null;
  return (
    <button
      type="button"
      onClick={() => openSettings({ section: 'devices' })}
      className="flex shrink-0 items-center gap-1.5 text-fg hover:underline"
    >
      <ArchiveX size={14} className="text-warning" />
      Board set aside
    </button>
  );
}

/** The coffee: lit while the Mac is held awake now (not just set to); a click opens the three choices and what holds now. */
function KeepAwakeButton({ s, busy, bar }: { s: ReturnType<typeof useStatusRow>; busy: boolean; bar: RefObject<HTMLDivElement | null> }) {
  const [open, setOpen] = useState(false);
  const lit = s.held ?? s.awake !== 'off';
  return (
    <Popover
      side="top"
      align="end"
      corner={bar}
      open={open}
      onOpenChange={setOpen}
      trigger={
        <button type="button" aria-label={`Keep awake: ${s.awake}${lit ? ', holding now' : ''}`} disabled={busy}>
          <span className={`flex items-center gap-1 ${lit ? 'text-fg' : ''}`}>
            <Coffee size={14} />
            <span className="hidden @[28rem]:inline">{lit ? 'Awake' : 'Awake off'}</span>
          </span>
        </button>
      }
    >
      <div className="flex w-80 flex-col gap-1">
        <p className="px-2 pb-1 text-xs font-medium text-muted">Keep the device awake</p>
        {AWAKE.map((a) => (
          <button
            key={a.mode}
            type="button"
            onClick={() => void s.setAwake(a.mode).catch((e: unknown) => toastFailed('Not changed', e))}
            className={`flex gap-2 rounded-md px-2 py-1.5 text-left ${s.awake === a.mode ? 'bg-selected' : 'hover:bg-hover/30'}`}
          >
            <Check size={14} className={`mt-0.5 shrink-0 ${s.awake === a.mode ? '' : 'invisible'}`} />
            <span className="flex flex-col">
              <span className="text-fg">{a.label}</span>
              <span className="text-xs text-muted">{a.line}</span>
            </span>
          </button>
        ))}
        {heldLine(s.awake, s.held) && <p className="border-t border-border px-2 pt-2 text-xs text-muted">{heldLine(s.awake, s.held)}</p>}
      </div>
    </Popover>
  );
}
