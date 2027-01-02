// What the papers on an agent's desk show while the pointer rests on them: the tasks they stand for, grouped as the Tasks panel groups
// them, a row each that opens its task.
import { useTasks } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import type { Task } from '@handline/client';
import type { ComponentProps, MouseEvent } from 'react';
import { taskOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { HoverCard } from '#src/ui/HoverCard.tsx';
import { grouped, look } from '#src/ui/taskLook.tsx';
import { queueOf, stepsOf } from '#src/town/marks.ts';
import type { Person } from '#src/town/model.ts';
import { useTownShown } from '#src/town/Windows.tsx';

/** The most rows the card lists; the rest are counted under them. */
const MOST = 8;

/** `trigger` (the papers of `person`) with the card over them; `list` and `title` are the whole list and its tab's name. */
export function PapersCard({
  person,
  trigger,
  list,
  title,
}: {
  person: Pick<Person, 'key' | 'task' | 'steps'>;
  trigger: ComponentProps<typeof HoverCard>['trigger'];
  list: string;
  title: string;
}) {
  const open = useTasks({ state: 'open' }).data?.items;
  const opensList = useCardOpen(list, title);
  const tasks = queueOf(open ?? [], person.key);
  // The first MOST rows, group by group.
  const groups = grouped(tasks).reduce<{ title: string; items: Task[]; of: number }[]>((out, g) => {
    const room = MOST - out.reduce((n, o) => n + o.items.length, 0);
    const items = g.items.slice(0, Math.max(0, room));
    return items.length ? [...out, { title: g.title, items, of: g.items.length }] : out;
  }, []);
  const more = tasks.length - Math.min(tasks.length, MOST);
  return (
    <HoverCard trigger={trigger} side="right" off={!tasks.length}>
      <div className="flex w-96 flex-col">
        {groups.map((g) => (
          <section key={g.title} className="flex flex-col">
            <h3 className="px-3 pt-1.5 pb-1 text-xs font-medium text-muted">
              {g.title} {g.of}
            </h3>
            {g.items.map((t, i) => (
              <Row key={t.id} t={t} ruled={i > 0} steps={t.id === person.task ? stepsOf(person.steps) : null} />
            ))}
          </section>
        ))}
        {more > 0 && (
          <button type="button" {...opensList} className="px-3 py-1.5 text-left text-xs text-muted hover:bg-hover/30">
            +{more} more
          </button>
        )}
      </div>
    </HoverCard>
  );
}

/** Opens `opens` as any row does by a drag and from its menu; a click, a middle click and Enter are the town's, where Cmd or the middle
 *  button pins. */
function useCardOpen(opens: string, title: string) {
  const { show, pin } = useTownShown();
  return {
    ...useOpenable(opens),
    // Enter on a button is a click of its own, with Cmd or without.
    onKeyDown: undefined,
    onClick: (e: MouseEvent) => (e.metaKey || e.ctrlKey ? pin : show)(opens, title),
    onAuxClick: (e: MouseEvent) => {
      if (e.button !== 1) return;
      e.preventDefault();
      pin(opens, title);
    },
  };
}

/** A task as the Tasks panel's rows draw one, on a line: its state's square, number, title and, the one being done, its steps done. */
function Row({ t, ruled, steps }: { t: Task; ruled: boolean; steps: ReturnType<typeof stepsOf> }) {
  const me = useMe();
  const s = look(t, me);
  const open = useCardOpen(taskOf(t.id), `T${t.id}`);
  return (
    <button
      type="button"
      {...open}
      className={`flex items-center gap-2.5 px-3 py-1.5 text-left text-sm hover:bg-hover/30 ${ruled ? 'border-t border-border' : ''}`}
    >
      <span className={`grid size-5 shrink-0 place-items-center rounded-md ${s.tone}`}>
        <s.icon size={12} strokeWidth={3} />
      </span>
      <span className="min-w-0 flex-1 truncate">
        <span className="mr-1 text-muted">T{t.id}</span>
        <span className="font-medium text-fg">{t.title}</span>
      </span>
      {steps && <span className="shrink-0 text-xs text-muted tabular-nums">{steps.text}</span>}
    </button>
  );
}
