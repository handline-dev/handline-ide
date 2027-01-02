// A task's fields that can be changed: assignee, priority and time box, each a label and its value; the value opens its choices.
import { ownerOf, shortLength } from '@handline/app-core/shared';
import { assignGroups } from '@handline/app-core/tasks';
import type { TaskDetail } from '@handline/client';
import { useAgents, useDirectory, useNameOf, useRead, useWrite } from '@handline/app-data';
import { useMe, useKept } from '@handline/app-react';
import { ChevronDown, Flag, Hourglass, Timer, User } from 'lucide-react';
import { ModelChip } from '#src/chat/agent/ModelChip.tsx';
import { SwitchLine, SwitchSteps } from '#src/chat/agent/SettingSwitch.tsx';
import { HelperTag } from '#src/ui/HelperTag.tsx';
import { useContext, useState, type ComponentProps, type ReactElement, type ReactNode, type SubmitEvent } from 'react';
import { Input } from '#src/ui/Field.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import type { Seat } from '#src/tools/TaskAlongside.tsx';
import { ClockBar, LeftWords, WholeTime, useLeft } from '#src/tools/TaskClock.tsx';
import { TaskSpend } from '#src/tools/TaskSpend.tsx';
import { NamePicker } from '#src/ui/NamePicker.tsx';
import { Popover } from '#src/ui/Popover.tsx';
import { Who } from '#src/ui/Who.tsx';
import { RunsOn } from '#src/tools/RunsOn.tsx';
import { PaneAgent } from '#src/layout/openTab.tsx';

const PRIORITIES = [1, 2, 3] as const;
const TIME_BOXES = ['30m', '1h', '2h', '4h', '8h'];

/** What can be changed, each a label and its value; the value opens its choices (a closed task shows them as words). */
export function Fields({
  t,
  open,
  seat,
  waits,
  barred,
}: {
  t: TaskDetail;
  open: boolean;
  seat: Seat | null;
  waits: ReactNode[];
  /** The page shows the bar of what holds the task. */
  barred: boolean;
}) {
  const edit = useWrite('task.edit');
  return (
    <FieldList>
      <Assignee t={t} open={open} seat={seat} />
      <RunsOn t={t} open={open} barred={barred} />
      <Field label="Priority" icon={<Flag size={14} />} value={t.priority ? `P${t.priority}` : 'None'} open={open}>
        {PRIORITIES.map((p) => (
          <MenuItem key={p} checked={t.priority === p} onClick={() => edit.mutate({ task: t.id, priority: p })}>
            P{p}
          </MenuItem>
        ))}
      </Field>
      <TimeBox t={t} open={open} />
      <WaitingOn waits={waits} />
    </FieldList>
  );
}

export function FieldList({ children }: { children: ReactNode }) {
  return (
    <dl className="grid items-start gap-x-6 gap-y-0.5 text-sm" style={{ gridTemplateColumns: 'auto minmax(0, 1fr)' }}>
      {children}
    </dl>
  );
}

/** What the task waits on, each on its own line; nothing when it waits on nothing. */
export function WaitingOn({ waits }: { waits: ReactNode[] }) {
  if (!waits.length) return null;
  return (
    <>
      <Label icon={<Hourglass size={14} />}>Waiting on</Label>
      <dd className="flex min-w-0 flex-col gap-y-0.5">{waits}</dd>
    </>
  );
}

const LIKELY = 5;

/** The assignee: a search over everyone, and before typing a short list of who is likely (who worked on it, near it in the team,
 * me, the owner now). A click or Enter hands it over; arrows move. An agent's or a helper's model is beside it while the task is open. */
function Assignee({ t, open, seat }: { t: TaskDetail; open: boolean; seat: Seat | null }) {
  const edit = useWrite('task.edit');
  const runs = useRead('agents.list', {}).data?.agents.some((a) => a.key === t.to);
  const choose = (to: string) => to !== t.to && edit.mutate({ task: t.id, owner: to });
  const who = (
    <>
      <Who k={t.to} />
      {seat && <HelperTag className="ml-1" />}
    </>
  );
  return (
    <>
      <Label icon={<User size={14} />}>Assignee</Label>
      <dd className="flex flex-wrap items-center gap-x-4">
        {open ? <AssignPicker t={t} trigger={<ValueButton>{who}</ValueButton>} onPick={choose} /> : <span className="text-fg">{who}</span>}
        {open && runs && (
          <>
            <ModelChip agent={t.to} />
            <SwitchLine agent={t.to} />
            <SwitchSteps agent={t.to} />
          </>
        )}
      </dd>
    </>
  );
}

/** Who to give the task to: a search over everyone, and before typing a short list of who is likely (who worked on it, in its
 * workspace, me, the owner now). A click or Enter picks; arrows move. */
export function AssignPicker({ t, trigger, onPick }: { t: TaskDetail; trigger: ReactElement; onPick: (to: string) => void }) {
  const me = useMe();
  const agents = useAgents().data?.agents ?? [];
  // The workspace the pane is seen from, else the task's own: its agents read bare and come first in a search.
  const seenFrom = useContext(PaneAgent) ?? t.to;
  const here = agents.find((a) => a.key === seenFrom)?.workspace;
  const nameOf = useNameOf(here);
  const directory = useDirectory();
  const own = (k: string) => ownerOf(directory, k);
  const groups = assignGroups(t, agents, { me, own });
  const to = own(t.to);
  const likely = groups.filter((g) => g.key !== 'rest').flatMap((g) => g.names);
  return (
    <NamePicker
      trigger={trigger}
      everyone={[...new Set([...groups.flatMap((g) => g.names), me, to])]}
      likely={[...new Set([...likely.slice(0, LIKELY - 2), me, to])]}
      label={(n) => (n === me ? 'Me' : nameOf(n))}
      words={(n) => (n === me ? `${nameOf(n)} me` : nameOf(n))}
      note={(n) => (n === to ? 'Now' : undefined)}
      own={(n) => !!here && agents.find((a) => a.key === n)?.workspace === here}
      onPick={onPick}
    />
  );
}

/** Like 45m, 1h30m, 2d: what the daemon takes as a duration. */
const DURATION = /^(\d+d)?(\d+h)?(\d+m)?$/;

/** The time box: what is left of it before its length, the length a usual one picked or any typed (Enter keeps it), and under them the
 * clock's bar. */
function TimeBox({ t, open }: { t: TaskDetail; open: boolean }) {
  const id = t.id;
  const value = t.time_box;
  const clockNow = useLeft(t);
  const edit = useWrite('task.edit');
  const [shown, setShown] = useState(false);
  const [typed, setTyped] = useKept(`time-box:${id}`, value ?? '');
  const [custom, setCustom] = useState(false);
  const ok = !!typed && DURATION.test(typed.trim());
  const save = (b: string) => {
    setShown(false);
    if (b === value) return;
    edit.mutate({ task: id, time_box: b });
  };
  const toggleEditor = (o: boolean) => {
    setShown(o);
    if (o) setTyped(value ?? '');
    if (!o) setCustom(false);
  };
  const saveValue = (e: SubmitEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (ok) save(typed.trim());
  };
  return (
    <>
      <Label icon={<Timer size={14} />}>Time box</Label>
      <dd className="flex min-w-0 flex-col">
        <span className="flex items-center gap-1 whitespace-nowrap">
          {clockNow && <LeftWords left={clockNow.left} />}
          {open ? (
            <Popover
              open={shown}
              onOpenChange={toggleEditor}
              trigger={<ValueButton>{value ?? (clockNow ? shortLength(clockNow.total) : 'None')}</ValueButton>}
            >
              <form className="flex w-52 flex-col gap-2" onSubmit={saveValue}>
                <div className="flex flex-wrap gap-1">
                  {TIME_BOXES.map((b) => (
                    <button
                      key={b}
                      type="button"
                      onClick={() => save(b)}
                      className={`h-6 rounded-md px-2 text-xs ${b === value ? 'bg-selected text-fg' : 'text-muted hover:bg-hover/30'}`}
                    >
                      {b}
                    </button>
                  ))}
                  {/* Another length is typed: the field shows only when asked for, or when the length now is not one of the usual. */}
                  {!custom && (
                    <button
                      type="button"
                      onClick={() => setCustom(true)}
                      className={`h-6 rounded-md px-2 text-xs ${value && !TIME_BOXES.includes(value) ? 'bg-selected text-fg' : 'text-muted hover:bg-hover/30'}`}
                    >
                      {value && !TIME_BOXES.includes(value) ? value : 'Other…'}
                    </button>
                  )}
                </div>
                {custom && (
                  <Input
                    autoFocus
                    value={typed}
                    onChange={(e) => setTyped(e.target.value)}
                    placeholder="45m, 1h30m, 2d"
                    aria-invalid={!!typed && !ok}
                  />
                )}
              </form>
            </Popover>
          ) : (
            <span className="text-fg">{value ?? 'None'}</span>
          )}
        </span>
        {clockNow ? <ClockBar t={t} left={clockNow.left} total={clockNow.total} /> : <WholeTime task={id} />}
        <TaskSpend spend={t.spend} />
      </dd>
    </>
  );
}

/** A field's value as a button: a faint fill and a chevron on hover say it can be changed. */
export function ValueButton({ shown, ...props }: ComponentProps<'button'> & { shown?: boolean }) {
  return (
    <button type="button" {...props} className="group -ml-2 flex h-7 items-center gap-1 rounded-md px-2 text-fg hover:bg-hover/30">
      {props.children}
      <ChevronDown size={12} className={`text-muted transition-opacity ${shown ? '' : 'opacity-0 group-hover:opacity-100'}`} />
    </button>
  );
}

/** A field's name, its icon before it. */
export function Label({ icon, children }: { icon: ReactNode; children: ReactNode }) {
  return (
    <dt className="flex h-7 items-center gap-2 text-muted">
      {icon}
      {children}
    </dt>
  );
}

function Field({
  label,
  icon,
  value,
  open,
  children,
}: {
  label: string;
  icon: ReactNode;
  value: string;
  open: boolean;
  children: ReactNode;
}) {
  return (
    <>
      <Label icon={icon}>{label}</Label>
      <dd>{open ? <Menu trigger={<ValueButton>{value}</ValueButton>}>{children}</Menu> : <span className="text-fg">{value}</span>}</dd>
    </>
  );
}
