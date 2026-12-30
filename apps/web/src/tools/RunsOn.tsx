// A task's Runs on row: the machine it runs on, what holds it there, and the Run on menu that moves it.
import { useTaskPlace, type RunOn } from '@handline/app-data';
import type { TaskDetail } from '@handline/client';
import { ArrowLeftRight, Server } from 'lucide-react';
import { useDevices } from '#src/settings/data/devices.ts';
import { Label, ValueButton } from '#src/tools/TaskFields.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { Menu, MenuItem, MenuLabel, MenuSeparator } from '#src/ui/Menu.tsx';
import { LoginActions } from '#src/usage/LoginNeed.tsx';

/** The machine this app runs on reads "This device", its name under it; the reader's other machines read by name. */
type RunOnChoice = RunOn['shared'][number];
const ownOf = (c: RunOnChoice, here: boolean): RunOnChoice => (here ? { ...c, title: 'This device', sub: c.sub ?? c.title } : c);

/** The Run on menu's items; `trigger` is what opens it, `foot` a note under them. */
export function RunOnMenu({ runOn, trigger, side, foot }: { runOn: RunOn; trigger: React.ReactElement; side?: 'top'; foot?: string }) {
  const { rows } = useDevices();
  const hereNode = rows.find((r) => r.here)?.node?.id;
  const item = (c: RunOnChoice) => (
    <MenuItem key={c.to} checked={c.current} note={c.sub} disabled={runOn.moving} onClick={() => runOn.move(c.to)}>
      {c.title}
    </MenuItem>
  );
  return (
    <Menu trigger={trigger} side={side} onOpen={runOn.refresh}>
      <MenuLabel>Run on</MenuLabel>
      {runOn.shared.map(item)}
      {runOn.shared.length > 0 && runOn.own.length > 0 && <MenuSeparator />}
      {runOn.own.map((c) => item(ownOf(c, c.to === hereNode)))}
      {foot && (
        <>
          <MenuSeparator />
          <p className="max-w-64 px-2 py-1 text-xs text-muted">{foot}</p>
        </>
      )}
    </Menu>
  );
}

/** Where the task runs; nothing for one machine and one person, and once it has no machine or has ended. */
export function RunsOn({ t, open }: { t: TaskDetail; open: boolean }) {
  const at = useTaskPlace(t);
  if (!at) return null;
  const { place, runOn } = at;
  const { line } = place;
  const value = (
    <>
      {place.device}
      {place.shared && <span className="text-muted"> · shared</span>}
    </>
  );
  const picks = open && place.canMove && !runOn.moving;
  return (
    <>
      <Label icon={<Server size={14} />}>Runs on</Label>
      <dd className="flex flex-wrap items-center gap-x-3">
        {picks ? (
          <RunOnMenu runOn={runOn} trigger={<ValueButton shown>{value}</ValueButton>} />
        ) : (
          <span className="flex h-7 items-center text-fg">{value}</span>
        )}
        {place.state?.kind === 'moving' && <Spinner size={14} />}
        {line && <span className={`text-xs ${line.tone === 'wait' ? 'text-warning-text' : 'text-muted'}`}>{line.text}</span>}
        {line?.action === 'take_over' && (
          <RunOnMenu
            runOn={runOn}
            trigger={
              <Button variant="primary" size="sm" icon={<ArrowLeftRight />} disabled={runOn.moving}>
                Take over
              </Button>
            }
          />
        )}
        {line?.action === 'login' && place.state?.kind === 'login' && <LoginActions need={place.state.need} bare size="sm" />}
      </dd>
    </>
  );
}
