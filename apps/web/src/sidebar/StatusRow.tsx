// The app's bottom bar: the status dot and this device (ClusterButton), the IDE | Town switch, Usage, keep-awake, Run · Pause · Off, the alerts' bell.
import { toastFailed } from '#src/ui/toastFailed.ts';
import { shownLeft } from '@handline/app-core/usage';
import { usePace } from '#src/usage/usePace.ts';
import { lookOf } from '#src/usage/tools.ts';
import { Check, ChevronRight, Coffee, Gauge, TriangleAlert, Unplug } from 'lucide-react';
import { AlertsButton } from '#src/requests/AlertsButton.tsx';
import { UpdateButton } from '#src/sidebar/UpdateButton.tsx';
import { useRef, useState, type RefObject } from 'react';
import type { KeepAwake } from '#src/settings/data/machine.ts';
import { Popover } from '#src/ui/Popover.tsx';
import { LoadButton } from '#src/sidebar/LoadButton.tsx';
import { LimitMark } from '#src/sidebar/LimitMark.tsx';
import { useMoveWatch } from '#src/workspace/MoveStatus.tsx';
import { ServersButton } from '#src/sidebar/ServersButton.tsx';
import { BackgroundButton } from '#src/sidebar/BackgroundButton.tsx';
import { ModeSwitch } from '#src/sidebar/ModeSwitch.tsx';
import { openSettings } from '#src/settings/open.ts';
import { WARN } from '#src/requests/warnings.ts';
import { useStatusRow, type Level } from '#src/sidebar/status.ts';
import { ClusterButton } from '#src/sidebar/ClusterButton.tsx';
import { useSelected } from '@handline/app-react';
import { useMasterName } from '#src/connection/master.tsx';
import { clockOrDay } from '@handline/app-core/shared';
import { useOpenable } from '#src/layout/openable.tsx';
import { useMainUpdating } from '#src/connection/mainUpdating.ts';
import { Spinner } from '#src/ui/Loading.tsx';

/** Each keep_awake choice's words; the choices and their order come from settings.list. */
const AWAKE: Record<KeepAwake, { label: string; line: string }> = {
  off: { label: 'Off', line: 'Sleeps as usual' },
  on: { label: 'Always on', line: 'Awake while Handline runs' },
  working: { label: 'While agents work', line: 'Awake while an agent works' },
};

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
  useMoveWatch();
  const s = useStatusRow();
  const busy = s.pending !== null;
  const bar = useRef<HTMLDivElement>(null);
  const usage = useOpenable('usage');
  // What the bar read last is stale while the master is gone: the bar says only that.
  const gone = useMasterGone();
  const wait = s.accountWait;
  const pace = usePace();
  const warn = wait !== null || pace?.ahead === true;
  const updating = useMainUpdating();
  if (gone && updating)
    return (
      <div ref={bar} className="@container flex h-7 shrink-0 items-center gap-3 border-t border-border bg-surface px-3 text-xs text-muted">
        <span role="status" className="flex min-w-0 items-center gap-2">
          <Spinner size={12} className="shrink-0" />
          <span className="shrink-0 font-medium text-fg">{`${updating.name} is updating`}</span>
          {updating.heardAt && (
            <span className="truncate">{`Read-only · as of ${clockOrDay(new Date(updating.heardAt).toISOString())}`}</span>
          )}
        </span>
        <span className="flex-1" />
        <UpdateButton bar={bar} />
        <AlertsButton bar={bar} />
      </div>
    );
  if (gone)
    return (
      <div ref={bar} className="@container flex h-7 shrink-0 items-center gap-3 bg-warning px-3 text-xs text-warning-fg">
        <MasterGone />
        <span className="flex-1" />
        <span className="shrink-0">Trying again…</span>
        {/* Their own colours are lost on the fill: they take the bar's. */}
        <span className="flex items-center gap-3 [&_*]:!text-warning-fg">
          <UpdateButton bar={bar} />
          <AlertsButton bar={bar} />
        </span>
      </div>
    );
  return (
    <div
      ref={bar}
      className={`@container flex h-7 shrink-0 items-center gap-3 whitespace-nowrap border-t border-border bg-surface px-3 text-xs text-muted ${busy ? 'opacity-60' : ''}`}
    >
      <ClusterButton bar={bar} host={s.host} dot={DOT[s.level]} />
      <ModeSwitch />
      <span className="flex min-w-0 flex-1 items-center gap-3">
        <span className="shrink-0">
          {/* Usage left the sidebar: this is its way in, so it shows before the week is read too. */}
          <button
            type="button"
            {...usage}
            title={wait ? wait.text : weekTitle(s.weeks)}
            className={`flex max-w-full min-w-0 items-center gap-1 pr-px tabular-nums hover:text-fg hover:underline ${warn ? 'text-warning-text' : ''}`}
          >
            {wait ? <TriangleAlert size={14} className="shrink-0" /> : <Gauge size={14} className="shrink-0" />}
            <span className="truncate">
              {wait
                ? `${wait.count === 1 ? '1 agent waits' : `${wait.count} agents wait`}${why(wait.text)}`
                : pace === null
                  ? 'Usage'
                  : `Usage · ${pace.text}`}
            </span>
          </button>
        </span>
        <span className="flex-1" />
        <Reason level={s.level} text={s.text} machine={s.machine} need={s.need} />
        <LimitMark bar={bar} />
      </span>
      <ServersButton bar={bar} />
      <BackgroundButton bar={bar} />
      <LoadButton bar={bar} />
      <KeepAwakeButton s={s} busy={busy} bar={bar} />
      <UpdateButton bar={bar} />
      <AlertsButton bar={bar} />
    </div>
  );
}

/** What the daemon's line says the agents wait on ("2 agents wait for an account: a usage limit"), as ` · usage limit`. */
const why = (line: string) => {
  const reason = line.split(': ')[1]?.replace(/^a /, '');
  return reason ? ` · ${reason}` : '';
};

/** The hover: a tool that runs short, else how much of its week each has left. */
function weekTitle(weeks: ReturnType<typeof useStatusRow>['weeks']): string | undefined {
  const several = weeks.length > 1;
  const short = weeks.filter((w) => w.short).map((w) => lookOf(w.vendor).name);
  if (short.length) return `At this rate the ${several ? `${short.join(' and ')} ` : ''}week runs out before it resets`; // copy-ok: the hover says what "Runs short" means
  const left = weeks.flatMap((w) =>
    w.left_pct === null ? [] : [`${several ? `${lookOf(w.vendor).name} · ` : ''}Week ${shownLeft(w.left_pct)}% left`],
  );
  return left.join('\n') || undefined;
}

/** What is wrong, in the daemon's words beside the dot; a click opens where it is fixed: the page of the machine the line is about, else
 *  the devices. Agents waiting for an account are Usage's to say. */
function Reason({ level, text, machine, need }: Pick<ReturnType<typeof useStatusRow>, 'level' | 'text' | 'machine' | 'need'>) {
  if (level === 'ok' || !text) return null;
  const Icon = level === 'down' ? Unplug : need === 'slow' ? WARN.slow : TriangleAlert;
  const body = (
    <>
      <Icon size={14} className={`shrink-0 ${level === 'down' ? 'text-danger' : 'text-warning-text'}`} />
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
  const open = { onClick: () => openSettings({ section: 'devices', ...(machine ? { device: machine } : {}) }) };
  return (
    <button type="button" title={text} {...open} className={cls}>
      {body}
      <ChevronRight size={14} className="shrink-0 text-muted" />
    </button>
  );
}

/** Whether the link to the daemon is gone: once it is lost, as the answers go off then too (a restart is ridden out, not said). */
function useMasterGone(): boolean {
  return useSelected((s) => s.lost);
}

/** While the link is gone, the one place that says so: whom it cannot reach and until when what shows is true. */
function MasterGone() {
  const { name, several } = useMasterName();
  const heard = useSelected((s) => s.heardAt);
  const master = name ? `Can't reach ${name}` : "Can't reach the team";
  const whom = several ? master : "Can't reach Handline";
  const since = heard ? `Read-only · as of ${clockOrDay(new Date(heard).toISOString())}` : null;
  return (
    <span role="status" title={since ? `${whom} · ${since}` : whom} className="flex min-w-0 items-center gap-3">
      <Unplug size={14} className="shrink-0" />
      <span className="shrink-0 font-medium">{whom}</span>
      {since && <span className="truncate">{since}</span>}
    </span>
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
        <button type="button" className="shrink-0" aria-label={`Keep awake: ${s.awake}${lit ? ', holding now' : ''}`} disabled={busy}>
          <span className={`flex items-center gap-1 ${lit ? 'text-fg' : ''}`}>
            <Coffee size={14} />
            <span className="hidden @[28rem]:inline">{lit ? 'Awake' : 'Awake off'}</span>
          </span>
        </button>
      }
    >
      <div className="flex w-80 flex-col gap-1">
        <p className="px-2 pb-1 text-xs font-medium text-muted">Keep the device awake</p>
        {s.awakeChoices
          .map((mode) => ({ mode, ...(AWAKE[mode] ?? { label: mode, line: '' }) }))
          .map((a) => (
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
