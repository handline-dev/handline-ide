import { MessageSquare } from 'lucide-react';
import { AnimatePresence, motion, useReducedMotion } from 'framer-motion';
import { createContext, useContext, useSyncExternalStore, type ReactNode } from 'react';
import type { HistoryRow, Task } from '@handline/client';
import { plainLine, type TaskEvent, withoutMarks } from '@handline/app-core';
import { useFeed, useNameOf, useTaskChanges, useTasks } from '@handline/app-data';
import { look } from '#src/ui/taskLook.tsx';
import { spring } from '#src/motion.ts';
import { clock } from '#src/format/time.ts';
import { Ago } from '#src/ui/Ago.tsx';
import { taskOfId } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';

/** Every card's tasks in a chat, read in one call before its rows draw (useChatRows), so a card draws with its state at once. */
export const ChatTasks = createContext<readonly Task[] | null>(null);

/** One task the card touched, with its changes, oldest first. */
type Touched = { id: string; events: TaskEvent[] };

/** An agent's task changes in one card: one row per task, where it stands now; a task changed again changes its row in place. */
export function TaskActivity({ events }: { events: TaskEvent[] }) {
  // Each task's state now, kept current by the tasks feed.
  const ids = [...new Set(events.map((e) => Number(e.id.slice(1))))];
  const read = useContext(ChatTasks);
  const own = useTasks({ ids }, { enabled: ids.length > 0 && !read }).data?.items ?? [];
  const now = new Map([...own, ...(read ?? [])].map((t) => [`T${t.id}`, t]));
  if (!events.length) return null;
  // In the order the tasks first came up, so a row stays where it is.
  const byTask = new Map<string, Touched>();
  for (const e of events) {
    const t = byTask.get(e.id) ?? { id: e.id, events: [] };
    t.events.push(e);
    byTask.set(e.id, t);
  }
  const touched = [...byTask.values()];
  return (
    <div className="mb-2 flex w-full min-w-0 flex-col items-start">
      <motion.div
        transition={spring}
        // Already there when the chat opens, it just shows; a card that comes later fades in with its line (the stream's AnimatePresence).
        initial={false}
        style={{ maxWidth: 'min(100%, 37.5rem)' }}
        className="overflow-hidden rounded-lg border border-border bg-bg text-sm"
      >
        <AnimatePresence initial={false}>
          {touched.map((t, i) => (
            <Row key={t.id} t={t} task={now.get(t.id)} ruled={i > 0} />
          ))}
        </AnimatePresence>
      </motion.div>
    </div>
  );
}

function Row({ t, task, ruled }: { t: Touched; task?: Task; ruled: boolean }) {
  const s = task ? look(task) : null;
  const last = t.events.at(-1)!;
  // Where it stands now: its last change ("Opened and assigned to lander", then the agent's word on it, then "Done"), each replacing the one
  // before in place. The agent's own words read in the chat's text color with a speech mark, not the change line's gray.
  const now = t.events.filter((e) => e.said || e.detail).at(-1);
  const said = now?.said;
  const line = said ?? (now?.kind === 'comment' ? plainLine(now.detail) : (now?.detail ?? ''));
  const shown = said ? (
    <span className="flex min-w-0 gap-1.5 text-sm text-fg">
      <MessageSquare size={13} className="mt-1 shrink-0 text-muted" aria-hidden />
      <span className="line-clamp-3 break-words">{said}</span>
    </span>
  ) : (
    <span className="truncate">{line}</span>
  );
  // On hover, when: the last change's time, each change's clock in its title.
  const ats = t.events.flatMap((e) => (e.at ? [e.at] : []));
  return (
    <motion.div
      // A row that comes in opens from no height, so the card grows to it.
      initial={{ opacity: 0, height: 0 }}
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
          className={`mt-0.5 grid size-5 shrink-0 place-items-center rounded-md text-accent-fg transition-colors duration-500 motion-reduce:transition-none ${s?.tone ?? 'bg-surface'}`}
        >
          {s && (
            <Swap k={s.word}>
              <s.icon size={12} strokeWidth={3} />
            </Swap>
          )}
        </span>
        <div className="min-w-0 flex-1">
          <div className="truncate">
            <span className="mr-1 text-muted">{t.id}</span>
            <span className={`font-medium ${task?.state === 'discarded' ? 'text-muted line-through' : 'text-fg'}`}>
              {task?.title || last.title}
            </span>
          </div>
          <div className="grid text-xs text-muted">
            {/* Words change in place once the task is read; the first reading just shows. */}
            {task ? <Swap k={line}>{shown}</Swap> : shown}
          </div>
        </div>
        {ats.length > 0 && (
          <time
            dateTime={ats.at(-1)}
            title={ats.map(clock).join(', ')}
            className="shrink-0 self-start text-xs leading-5 text-muted opacity-0 transition-opacity group-hover:opacity-100 group-focus-visible:opacity-100"
          >
            <Ago at={ats.at(-1)!} />
          </time>
        )}
      </button>
    </motion.div>
  );
}

/** What it shows, changed in place: the old words slide up and out as the new come in under them; at once when motion is reduced. */
function Swap({ k, children }: { k: string; children: ReactNode }) {
  const still = useReducedMotion();
  const t = still ? { duration: 0 } : spring;
  return (
    <AnimatePresence initial={false}>
      <motion.span
        key={k}
        initial={{ opacity: 0, y: '60%' }}
        animate={{ opacity: 1, y: 0 }}
        // The old words leave quicker than the new come in, so the two hardly overlap.
        exit={{ opacity: 0, y: '-60%', transition: still ? { duration: 0 } : { duration: 0.12 } }}
        transition={t}
        className="col-start-1 row-start-1 flex min-w-0"
      >
        {children}
      </motion.span>
    </AnimatePresence>
  );
}

/** One task change, read from its history row: what kind of change, and the line under its title. */
function fromRow({
  task,
  title,
  rows,
  nameOf,
}: {
  task: number;
  title: string;
  rows: HistoryRow[];
  nameOf: (key: string) => string;
}): TaskEvent | null {
  const id = `T${task}`;
  const key = `${task}:${rows[0].at}`;
  const at = rows[0].at;
  const state = rows.find((r) => r.field === 'state');
  if (state?.was === '' || rows.some((r) => r.field === 'title' && r.was === ''))
    return {
      key,
      at,
      kind: 'add',
      id,
      title,
      to: assignee(rows),
      detail: assignee(rows) ? `Opened and assigned to ${nameOf(assignee(rows)!)}` : 'Opened',
    };
  if (state?.now === 'done') return { key, at, kind: 'done', id, title, detail: 'Done', before: state.was, after: 'done' };
  if (state?.now === 'discarded') return { key, at, kind: 'discard', id, title, detail: 'Discarded' };
  const who = rows.find((r) => r.field === 'assignee');
  if (who)
    return {
      key,
      at,
      kind: 'handoff',
      id,
      title,
      to: who.now,
      detail: `Handed to ${nameOf(who.now)}`,
      before: who.was || 'nobody',
      after: who.now,
    };
  const r = rows[0];
  if (r.field === 'blocked_by')
    return { key, at, kind: 'edit', id, title, detail: r.now ? `Waits on ${r.now}` : `No longer waits on ${r.was}` };
  if (r.field === 'comment') return { key, at, kind: 'edit', id, title, detail: `Commented: ${withoutMarks(r.now).replace(/\s+/g, ' ')}` };
  if (r.field === 'body') return { key, at, kind: 'edit', id, title, detail: 'Brief edited' };
  if (r.field === 'state') return { key, at, kind: 'edit', id, title, detail: `Moved to ${r.now}` };
  return {
    key,
    at,
    kind: 'edit',
    id,
    title,
    detail: r.field === 'title' ? 'Renamed' : `Changed ${r.field}`,
    before: r.was || '—',
    after: r.now || '—',
  };
}
const assignee = (rows: HistoryRow[]) => rows.find((r) => r.field === 'assignee')?.now;

/** Per agent, the task changes it made while this page is open, kept across chat switches. */
const made = new Map<string, TaskEvent[]>();
const heard = new Set<() => void>();
const NONE: TaskEvent[] = [];
const listen = (f: () => void) => {
  heard.add(f);
  return () => void heard.delete(f);
};

/** The task changes `agent` makes from now on: each task.changed is matched to its newest history row, and kept when the agent made it. */
export function useTaskActivity(agent: string): TaskEvent[] {
  useFeed('tasks');
  const nameOf = useNameOf();
  useTaskChanges((t, now) => {
    const by = now[0].by;
    const ev = fromRow({ task: t.id, title: t.title, rows: now, nameOf });
    if (!ev) return;
    const list = made.get(by) ?? [];
    if (list.some((x) => x.key === ev.key)) return;
    made.set(by, [...list, ev]);
    for (const f of heard) f();
  });
  // Through the store's subscription: React Compiler caches a plain `made.get(agent)` by `agent`.
  return useSyncExternalStore(listen, () => made.get(agent) ?? NONE);
}
