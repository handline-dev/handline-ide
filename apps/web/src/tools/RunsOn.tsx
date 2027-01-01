// A task's Runs on row: the machine it runs on, what holds it there, and the Run on menu that moves it.
import { moveConfirmOf, useAgents, useMoveSteps, useNameOf, useTaskPlace, type RunOn, type useAgentPlace } from '@handline/app-data';
import { activityOf } from '@handline/app-core/shared';
import type { TaskDetail } from '@handline/client';
import { ArrowLeftRight, ArrowRightLeft, KeyRound, Server } from 'lucide-react';
import { cloneElement, useState } from 'react';
import { confirmAt } from '#src/ui/confirmAt.tsx';
import { Mark } from '#src/workspace/MoveSteps.tsx';
import { useDevices } from '#src/settings/data/devices.ts';
import { DeviceChoice } from '#src/tools/DeviceChoice.tsx';
import { Label, ValueButton } from '#src/tools/TaskFields.tsx';
import { StartNow } from '#src/tools/StartNow.tsx';
import { openTakeOver } from '#src/tools/TakeOverDialog.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { Menu, MenuItem, MenuLabel, MenuSeparator } from '#src/ui/Menu.tsx';
import { LoginActions } from '#src/usage/LoginNeed.tsx';

type Choice = RunOn['shared'][number];

/** A menu of devices, Automatic first, then this Mac and the rest: Run on and Start on. `foot` is a note under them. */
export function DeviceMenu({
  label,
  shared,
  own,
  pick,
  disabled,
  trigger,
  side,
  foot,
  onOpen,
  detail,
}: {
  label: string;
  shared: Choice[];
  own: Choice[];
  pick: (to: string) => void;
  disabled?: boolean;
  trigger: React.ReactElement;
  side?: 'top';
  foot?: string;
  onOpen: () => void;
  detail?: (to: string) => string | null;
}) {
  const { rows } = useDevices();
  const hereNode = rows.find((r) => r.here)?.node?.id;
  const item = (c: Choice) => (
    <MenuItem key={c.to} checked={c.current} disabled={disabled || !!c.unavailable} dimsItself={!!c.unavailable} onClick={() => pick(c.to)}>
      <span className="flex items-center gap-2 whitespace-nowrap">
        <DeviceChoice choice={c} here={c.to === hereNode} />
        {detail?.(c.to) && (
          <span className="flex shrink-0 items-center gap-1 text-xs text-warning-text">
            {detail(c.to)?.includes('Not logged in') && <KeyRound size={12} aria-hidden />}
            {detail(c.to)}
          </span>
        )}
      </span>
    </MenuItem>
  );
  const all = [...shared, ...own];
  const isAny = (c: Choice) => c.to === 'automatic' || c.to === 'shared';
  const automatic = all.filter(isAny);
  const devices = all.filter((c) => !isAny(c)).sort((a, b) => Number(b.to === hereNode) - Number(a.to === hereNode));
  return (
    <Menu trigger={trigger} side={side} align={side ? 'end' : 'start'} onOpen={onOpen}>
      <MenuLabel>{label}</MenuLabel>
      {automatic.map(item)}
      {automatic.length > 0 && devices.length > 0 && <MenuSeparator />}
      {devices.map(item)}
      {foot && (
        <>
          <MenuSeparator />
          <p className="max-w-64 px-2 py-1 text-xs text-muted">{foot}</p>
        </>
      )}
    </Menu>
  );
}

/** The Run on menu; `trigger` is what opens it. */
export function RunOnMenu({ runOn, trigger, side, foot }: { runOn: RunOn; trigger: React.ReactElement; side?: 'top'; foot?: string }) {
  return (
    <DeviceMenu
      label="Run on"
      shared={runOn.shared}
      own={runOn.own}
      pick={runOn.move}
      disabled={runOn.moving}
      trigger={trigger}
      side={side}
      foot={foot}
      onOpen={runOn.refresh}
    />
  );
}

type Place = NonNullable<ReturnType<typeof useAgentPlace>['at']>['place'];

/** What moves a task: the Run on menu, or while its device is offline the Change device dialog, which says what is lost. */
export function MoveMenu({
  task,
  place,
  runOn,
  trigger,
  side,
  foot,
}: {
  task: number;
  place: Place;
  runOn: RunOn;
  trigger: React.ReactElement<{ onClick?: () => void }>;
  side?: 'top';
  foot?: string;
}) {
  if (place.held?.kind !== 'offline') return <RunOnMenu runOn={runOn} trigger={trigger} side={side} foot={foot} />;
  return cloneElement(trigger, { onClick: () => void openTakeOver([{ task, from: place.node }]) });
}

/** The steps of a move under way; one this page never saw is left out. */
function MoveProgress({ action, stage, to }: { action: number; stage: string; to: string }) {
  return (
    <ul className="flex basis-full flex-col gap-1.5 pt-1 pb-1">
      {useMoveSteps({ action, stage, to }).map((row) => (
        <li key={row.step} className={`flex items-center gap-2 ${row.state === 'next' ? 'text-muted' : 'text-fg'}`}>
          <Mark state={row.state} />
          <span>{row.words}</span>
          {row.note && <span className="text-xs text-muted">{row.note}</span>}
        </li>
      ))}
    </ul>
  );
}

/** Where the task runs; nothing for one machine and one person but while it is sent there, and once it has no machine or has ended.
 *  Under a bar (`barred`) that says its device is offline or did not start it, the row goes. */
export function RunsOn({ t, open, barred }: { t: TaskDetail; open: boolean; barred: boolean }) {
  const at = useTaskPlace(t);
  const [anchor, setAnchor] = useState<HTMLSpanElement | null>(null);
  const nameOf = useNameOf();
  const holder = t.acting ?? t.to;
  const agent = useAgents().data?.agents.find((a) => a.key === holder);
  const said = at?.place.state?.kind === 'offline' || at?.place.state?.kind === 'unstarted';
  if (!at || (barred && said)) return null;
  const { place } = at;
  const { line } = place;
  // A pick that moves asks first, at the value; one that only keeps the device moves nothing.
  const ask = (to: string) => {
    const choice = [...at.runOn.shared, ...at.runOn.own].find((c) => c.to === to);
    const button = anchor?.querySelector('button') ?? anchor;
    if (!at.runOn.moves(to) || !choice || !button) return at.runOn.move(to);
    void confirmAt(button, {
      ...moveConfirmOf({
        agent: nameOf(holder),
        device: choice.leastBusy ?? choice.title,
        turn: !!agent && activityOf(agent) === 'working',
        edits: at.runOn.edits,
      }),
      icon: <ArrowRightLeft />,
    }).then((ok) => ok && at.runOn.moveNow(to));
  };
  const runOn = { ...at.runOn, move: ask };
  const moving = place.state?.kind === 'moving' ? place.state : null;
  const steps = moving && moving.stage !== 'wait';
  const value = (
    <span>
      {place.device}
      {place.shared && <span className="text-muted"> · shared</span>}
    </span>
  );
  const picks = open && place.canMove && !runOn.moving && t.state !== 'queued';
  // A send that failed left the task where it was: only its words and Start now.
  const unstarted = place.state?.kind === 'unstarted';
  return (
    <>
      <Label icon={<Server size={14} />}>Runs on</Label>
      <dd className="flex flex-wrap items-center gap-x-3">
        {unstarted ? null : picks ? (
          <span ref={setAnchor} className="flex">
            <MoveMenu task={t.id} place={place} runOn={runOn} trigger={<ValueButton shown>{value}</ValueButton>} />
          </span>
        ) : (
          <span className="flex h-7 items-center text-fg">{value}</span>
        )}
        {((moving && !steps) || place.state?.kind === 'starting') && <Spinner size={14} />}
        {line && <span className={`text-xs ${line.tone === 'wait' ? 'text-warning-text' : 'text-muted'}`}>{line.text}</span>}
        {line?.action === 'take_over' && (
          <MoveMenu
            task={t.id}
            place={place}
            runOn={runOn}
            trigger={
              <Button variant="primary" size="sm" icon={<ArrowLeftRight />} disabled={runOn.moving}>
                Change device
              </Button>
            }
          />
        )}
        {line?.action === 'start' && <StartNow task={t} />}
        {line?.action === 'login' && place.state?.kind === 'login' && <LoginActions need={place.state.need} bare size="sm" />}
        {moving && steps && <MoveProgress action={moving.action} stage={moving.stage} to={moving.to} />}
      </dd>
    </>
  );
}
