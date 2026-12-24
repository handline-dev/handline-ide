// Another person as you meet them: where they are now, and the tasks that wait between you two, each count opening its tasks. On their
// row in Settings > People, and in the card a click on them opens in Town. Never a chat.
import { useRead, useTasks } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import type { Person, Task } from '@handline/client';
import { Building2, Smartphone } from 'lucide-react';
import type { ReactNode } from 'react';
import { taskOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { HereDot } from '#src/settings/PersonFace.tsx';
import { goToTurnOf } from '#src/tools/TaskTurn.ts';
import { Disclosure } from '#src/ui/Disclosure.tsx';
import { FoldChevron } from '#src/ui/FoldChevron.tsx';
import { Popover } from '#src/ui/Popover.tsx';
import { look } from '#src/ui/taskLook.tsx';

/** The office they have open, or Phone; nothing while they are away or have none open. */
export function PersonPlace({ p }: { p: Person }) {
  const spaces = useRead('workspaces.list', {}).data?.workspaces;
  const phone = p.office === 'phone';
  const name = phone ? 'Phone' : spaces?.find((w) => w.key === p.office)?.name;
  if (!p.here || !name) return null;
  const Icon = phone ? Smartphone : Building2;
  return (
    <span className="flex min-w-0 items-center gap-1 text-xs text-muted">
      <Icon size={12} className="shrink-0" aria-hidden />
      <span className="truncate" title={name}>
        {name}
      </span>
    </span>
  );
}

const onYou = (n: number) => `${n} ${n === 1 ? 'waits' : 'wait'} on you`;

/** Opens a task at its open turn, as a Your turn row does. */
const useOpensTurn = (task: number) => useOpenable(taskOf(task), { onOpen: () => goToTurnOf(task) });

/** A button that opens the one task it counts. */
function OpensOne({ task, className, label, children }: { task: number; className: string; label?: string; children: ReactNode }) {
  return (
    <button type="button" aria-label={label} {...useOpensTurn(task)} className={className}>
      {children}
    </button>
  );
}

/** A row per task: its state's square, number and title; a click opens it. */
export function TaskRows({ ids }: { ids: number[] }) {
  const read = useTasks({ ids }).data?.items;
  return (
    <div className="flex max-h-80 flex-col overflow-y-auto">
      {ids.map((id) => (
        <TaskRow key={id} id={id} task={read?.find((t) => t.id === id)} />
      ))}
    </div>
  );
}

function TaskRow({ id, task }: { id: number; task: Task | undefined }) {
  const me = useMe();
  const s = task && look(task, me);
  return (
    <button
      type="button"
      {...useOpensTurn(id)}
      className="flex h-8 min-w-0 items-center gap-2 rounded-sm px-1 text-left text-sm outline-none hover:bg-hover focus-visible:bg-hover"
    >
      <span className={`grid size-5 shrink-0 place-items-center rounded-md ${s?.tone ?? 'bg-surface'}`}>
        {s && <s.icon size={12} strokeWidth={3} />}
      </span>
      <span className="shrink-0 text-muted tabular-nums">T{id}</span>
      <span className="min-w-0 truncate">{task?.title}</span>
    </button>
  );
}

const COUNT = 'shrink-0 rounded-sm text-xs outline-none hover:underline focus-visible:underline';

/** A count on a row: its one task opens on a click; of several, a list to pick from. */
function Count({ ids, tone, label, children }: { ids: number[]; tone: string; label: string; children: ReactNode }) {
  if (ids.length === 1)
    return (
      <OpensOne task={ids[0]} label={label} className={`${COUNT} ${tone}`}>
        {children}
      </OpensOne>
    );
  return (
    <Popover
      align="end"
      trigger={
        <button type="button" aria-label={label} className={`${COUNT} ${tone}`}>
          {children}
        </button>
      }
    >
      <div className="-m-2 w-80">
        <TaskRows ids={ids} />
      </div>
    </Popover>
  );
}

/** Their row's counts, yours first; nothing where nothing waits. */
export function RowWaits({ p }: { p: Person }) {
  const { on_you: yours = [], on_them: theirs = [] } = p.waits ?? {};
  return (
    <span className="mr-1 flex items-center gap-1.5 text-xs text-muted">
      {yours.length > 0 && (
        <Count ids={yours} tone="text-accent" label={`${p.display_name}: ${onYou(yours.length)}`}>
          {onYou(yours.length)}
        </Count>
      )}
      {yours.length > 0 && theirs.length > 0 && <span aria-hidden>·</span>}
      {theirs.length > 0 && (
        <Count ids={theirs} tone="text-muted" label={`${p.display_name}: you wait on ${theirs.length}`}>
          you wait on {theirs.length}
        </Count>
      )}
    </span>
  );
}

const LINE = 'flex h-8 w-full items-center justify-between rounded-sm px-2 text-left outline-none hover:bg-hover focus-visible:bg-hover';

/** A count in the card: its one task opens on a click; several unfold under it. */
function CardLine({ ids, tone = '', children }: { ids: number[]; tone?: string; children: ReactNode }) {
  if (!ids.length) return null;
  return (
    <div className="border-t border-border py-0.5">
      {ids.length === 1 ? (
        <OpensOne task={ids[0]} className={`${LINE} ${tone}`}>
          {children}
          <FoldChevron open={false} />
        </OpensOne>
      ) : (
        <Disclosure
          className={`${LINE} ${tone}`}
          summary={(open) => (
            <>
              {children}
              <FoldChevron open={open} />
            </>
          )}
        >
          <div className="px-1 pb-1">
            <TaskRows ids={ids} />
          </div>
        </Disclosure>
      )}
    </div>
  );
}

/** What a click on another person opens: who, where they are now, and what waits between you two. */
export function PersonWaitsCard({ person }: { person: string }) {
  const p = useRead('people.list', {}).data?.people.find((x) => x.key === person);
  if (!p) return null;
  return (
    <div className="flex w-max max-w-64 min-w-44 flex-col text-sm">
      <div className="flex flex-col gap-0.5 px-2 py-1.5">
        <span className="flex min-w-0 items-center gap-1.5">
          {p.here && <HereDot />}
          <span className="truncate font-medium">{p.display_name}</span>
        </span>
        <PersonPlace p={p} />
      </div>
      <CardLine ids={p.waits?.on_you ?? []} tone="text-accent">
        {onYou(p.waits?.on_you.length ?? 0)}
      </CardLine>
      <CardLine ids={p.waits?.on_them ?? []}>You wait on {p.waits?.on_them.length}</CardLine>
    </div>
  );
}
