import { useMe } from '@handline/app-react';
import { MessageSquare } from 'lucide-react';
import { AnimatePresence, motion } from 'framer-motion';
import { createContext, useContext, useState } from 'react';
import type { Task } from '@handline/client';
import type { TaskEvent } from '@handline/app-core/chat';
import { usePreview } from '#src/ui/refs.tsx';
import { look } from '#src/ui/taskLook.tsx';
import { spring } from '#src/motion.ts';
import { clockTime } from '@handline/app-core/shared';
import { Ago } from '#src/ui/Ago.tsx';
import { taskOfId } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';

/** Every card's tasks in a chat, read with its lines (chat.page), so a card draws with its state at once. */
export const ChatTasks = createContext<readonly Task[]>([]);

/** One task the card touched, with its changes, oldest first. */
type Touched = { id: string; events: TaskEvent[] };

/** An agent's task changes in one card: one row per task, where it stands now; a task changed again changes its row in place. `joined`:
 * a card drawn right above or below this one, which it shares a border with. */
export function TaskActivity({ events, joined }: { events: TaskEvent[]; joined: { above: boolean; below: boolean } }) {
  const now = new Map(useContext(ChatTasks).map((t) => [`T${t.id}`, t]));
  const ids = [...new Set(events.map((e) => e.id))].join();
  const [drawn, setDrawn] = useState({ ids, before: ids });
  if (drawn.ids !== ids) setDrawn({ ids, before: drawn.ids });
  if (!events.length) return null;
  // In the order the tasks first came up, so a row stays where it is.
  const byTask = new Map<string, Touched>();
  for (const e of events) {
    const t = byTask.get(e.id) ?? { id: e.id, events: [] };
    t.events.push(e);
    byTask.set(e.id, t);
  }
  const touched = [...byTask.values()];
  // Rows an older page adds sit above one already drawn: they just show. A new one below them opens.
  const before = new Set(drawn.before.split(','));
  const last = touched.map((t) => before.has(t.id)).lastIndexOf(true);
  return (
    <div className={`flex w-full min-w-0 flex-col items-start ${joined.below ? '' : 'mb-2'}`}>
      <div
        style={{ maxWidth: 'min(100%, 37.5rem)' }}
        className={`overflow-hidden rounded-lg border border-border bg-bg text-sm ${joined.above || joined.below ? 'w-full' : ''} ${joined.above ? 'rounded-t-none border-t-0' : ''} ${joined.below ? 'rounded-b-none' : ''}`}
      >
        <AnimatePresence initial={false}>
          {touched.map((t, i) => (
            <Row key={t.id} t={t} task={now.get(t.id)} ruled={i > 0} opens={i > last} />
          ))}
        </AnimatePresence>
      </div>
    </div>
  );
}

function Row({ t, task, ruled, opens }: { t: Touched; task?: Task; ruled: boolean; opens: boolean }) {
  const me = useMe();
  const s = task ? look(task, me) : null;
  const last = t.events.at(-1)!;
  // Where the task starts in this chat its title is in full; a card of it in a later part says what happened there, its title muted.
  const begins = t.events.some((e) => e.kind === 'add' || e.kind === 'start');
  // Where it stands now: its last change ("Opened and assigned to lander", then the agent's word on it, then "Done"), each replacing the one
  // before in place. The agent's own words read in the chat's text color with a speech mark, not the change line's gray.
  const now = t.events.filter((e) => e.said || e.detail).at(-1);
  const said = now?.said;
  const preview = usePreview();
  const line = preview(said ?? now?.detail);
  const shown = said ? (
    <span className="flex min-w-0 gap-1.5 text-sm text-fg">
      <MessageSquare size={13} className="mt-1 shrink-0 text-muted" aria-hidden />
      <span className="line-clamp-3 break-words">{line}</span>
    </span>
  ) : now?.kind === 'comment' ? (
    <span className="flex min-w-0 items-center gap-1.5">
      <MessageSquare size={13} className="shrink-0" aria-hidden />
      <span className="truncate">{line}</span>
    </span>
  ) : (
    <span className="truncate">{line}</span>
  );
  // On hover, when: the last change's time, each change's clock in its title.
  const ats = t.events.flatMap((e) => (e.at ? [e.at] : []));
  return (
    <motion.div
      // A new row opens from no height, so the card grows to it.
      initial={opens ? { opacity: 0, height: 0 } : false}
      animate={{ opacity: 1, height: 'auto' }}
      exit={{ opacity: 0, height: 0 }}
      transition={spring}
      className="overflow-hidden"
    >
      {/* A click opens the task, whose Activity has every change. */}
      <button
        type="button"
        {...useOpenable(taskOfId(t.id))}
        className={`group flex w-full gap-2.5 px-3 py-2 text-left hover:bg-hover/30 ${ruled ? 'border-t border-border' : ''}`}
      >
        <span
          className={`mt-0.5 grid size-5 shrink-0 place-items-center rounded-md transition-colors duration-500 motion-reduce:transition-none ${s?.tone ?? 'bg-surface'}`}
        >
          {s && <s.icon size={12} strokeWidth={3} />}
        </span>
        <div className="min-w-0 flex-1">
          <div className="truncate">
            <span className="mr-1 text-muted">{t.id}</span>
            <span className={`font-medium ${task?.state === 'discarded' ? 'text-muted line-through' : begins ? 'text-fg' : 'text-muted'}`}>
              {task?.title || last.title}
            </span>
          </div>
          <div className="grid text-xs text-muted">{shown}</div>
        </div>
        {ats.length > 0 && (
          <time
            dateTime={ats.at(-1)}
            title={ats.map(clockTime).join(', ')}
            className="shrink-0 self-start text-xs leading-5 text-muted opacity-0 transition-opacity group-hover:opacity-100 group-focus-visible:opacity-100"
          >
            <Ago at={ats.at(-1)!} />
          </time>
        )}
      </button>
    </motion.div>
  );
}
