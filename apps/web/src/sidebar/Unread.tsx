// The founder's unread view: a button on the agents' heading with how many agents wrote to them unread, which swaps the sidebar's
// sections for a flat list of those agents (NavPrefs.unread_only, kept by the daemon across the founder's devices); and a folded
// workspace's marks, so what waits inside shows without unfolding it.
import { Linked } from '#src/ui/Markdown.tsx';
import {
  byWorkspace,
  foldMarks,
  unreadAgents,
  unreadCount,
  previewText,
  type Directory,
  activityOf,
  type Activity,
} from '@handline/app-core/shared';
import { useAgents, useDirectory, useNameOf, useNav } from '@handline/app-data';
import type { AgentView } from '@handline/client';
import { MessageSquareDot } from 'lucide-react';
import { useEffect, useState } from 'react';
import { holdLine } from '#src/layout/agentList.ts';
import { inTown } from '#src/layout/appMode.ts';
import { chatOf } from '#src/layout/kinds.tsx';
import { markOf, Row } from '#src/sidebar/Row.tsx';
import { ActivityIcon } from '#src/ui/activityIcon.tsx';
import { Empty } from '#src/ui/Empty.tsx';

/** At the right of the agents' heading: pressed while the unread view is on; a click turns it on or off. */
export function UnreadButton() {
  const { nav, change } = useNav();
  const n = unreadCount(useAgents().data?.agents ?? []);
  const on = nav.unread_only;
  return (
    <button
      type="button"
      title={n ? `${n} ${n === 1 ? 'agent' : 'agents'} wrote to you` : 'Unread'}
      aria-pressed={on}
      onClick={() => change({ unread_only: !on })}
      className={`flex h-6 items-center gap-1 rounded-md px-1.5 text-xs tabular-nums outline-none hover:text-fg focus-visible:text-fg ${on ? 'bg-selected text-fg' : n ? 'text-accent' : 'text-muted'}`}
    >
      <MessageSquareDot size={14} />
      {n > 0 && n}
    </button>
  );
}

/** The unread view: the agents that wrote to the founder, newest first, as workspace/agent; one read here stays until the view is
 * left. Esc, like a second click, goes back. */
export function UnreadList({ shown, here, onSelect }: { shown: string[]; here?: string; onSelect: (name: string) => void }) {
  const { change } = useNav();
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement | null;
      // An Esc another thing took (a menu, a popover closing) is not for this view, nor one in the town over it.
      if (e.defaultPrevented || e.key !== 'Escape' || inTown() || t?.closest('input, textarea, [contenteditable], [role=dialog]')) return;
      change({ unread_only: false });
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [change]);
  return <UnreadRows selected={(key) => markOf(shown, here, key)} onSelect={onSelect} onClear={() => change({ unread_only: false })} />;
}

/** The agents that wrote to the founder unread, newest first, as workspace/agent: the unread view's rows, and the Unread tab's (the town's
 *  mailbox). One read here stays until the list is left. */
export function UnreadRows({
  selected,
  onSelect,
  onClear,
}: {
  selected?: (key: string) => boolean | 'other';
  onSelect: (name: string) => void;
  onClear?: () => void;
}) {
  const agents = useAgents().data?.agents ?? [];
  const nameOf = useNameOf();
  const directory = useDirectory();
  const names = new Map(byWorkspace(directory, agents).flatMap((g) => g.agents.map((a) => [a.key, g.workspace?.name] as const)));
  // Every agent shown since the list opened, so reading one does not take its row away.
  const [kept, setKept] = useState<ReadonlySet<string>>(() => new Set());
  const list = unreadAgents(agents, kept);
  // Set while rendering (it adjusts state, no effect): a row once listed is kept.
  const fresh = list.filter((a) => !kept.has(a.key));
  if (fresh.length) setKept(new Set([...kept, ...fresh.map((a) => a.key)]));
  if (!list.length) return <Empty text="No unread messages" onClear={onClear} />;
  return (
    <div className="flex flex-col gap-0.5">
      {list.map((a) => (
        <Row
          key={a.key}
          opens={chatOf(a.key)}
          title={names.get(a.key) ? `${names.get(a.key)}/${nameOf(a.key)}` : nameOf(a.key)}
          icon={<ActivityIcon act={activityOf(a)} cacheUntil={a.cache_until} />}
          selected={selected?.(a.key) ?? false}
          onShow={() => onSelect(a.key)}
          note={holdLine(a) ? <Linked text={holdLine(a)!} /> : noteOf(directory, a)}
          unread={a.founder_unread ?? 0}
        />
      ))}
    </div>
  );
}

const noteOf = (dir: Directory, a: AgentView) => previewText(dir, a.last_to_founder?.text);

/** What a workspace's list is narrowed to: an activity's agents, or those with unread messages. */
export type GroupFilter = Activity | 'unread';

/** Each workspace's filter, kept only while the window is open; Esc lets go of all. */
export function useGroupFilters() {
  const [filters, setFilters] = useState<Readonly<Record<string, GroupFilter>>>({});
  const any = Object.keys(filters).length > 0;
  useEffect(() => {
    if (!any) return;
    const onKey = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement | null;
      if (e.defaultPrevented || e.key !== 'Escape' || inTown() || t?.closest('input, textarea, [contenteditable], [role=dialog]')) return;
      setFilters({});
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [any]);
  const set = (ws: string, f: GroupFilter | undefined) => setFilters(({ [ws]: _, ...rest }) => (f ? { ...rest, [ws]: f } : rest));
  return { filters, set };
}

export const matchesFilter = (a: AgentView, f: GroupFilter) => (f === 'unread' ? (a.founder_unread ?? 0) > 0 : activityOf(a) === f);

/** A workspace's marks at the right of its header: each state's agent-row icon with its count, then unread; none at zero. Pressing
 *  one narrows the workspace's list to those agents. Folded, they are all the row says, so none gives way. */
export function FoldMarks({
  agents,
  filter,
  folded,
  onFilter,
}: {
  agents: AgentView[];
  filter?: GroupFilter;
  folded: boolean;
  onFilter: (f: GroupFilter) => void;
}) {
  const marks = foldMarks(agents.map((a) => activityOf(a)));
  const unread = unreadCount(agents);
  if (!marks.length && !unread && !filter) return null;
  const mark = ({
    filter: f,
    n,
    icon,
    title,
    tone = '',
    narrow: giveway = '',
  }: {
    /** Classes that hide it on a narrow heading, unless it is the one pressed. */
    narrow?: string;
    filter: GroupFilter;
    n: number;
    icon: React.ReactNode;
    title: string;
    tone?: string;
  }) => (
    <button
      key={f}
      type="button"
      title={title}
      aria-pressed={filter === f}
      onClick={() => onFilter(f)}
      className={`flex h-5 items-center gap-1 rounded-md px-1 outline-none @[15rem]:px-1.5 hover:text-fg focus-visible:text-fg ${filter === f ? 'bg-selected text-fg' : `${tone} ${folded ? '' : giveway}`}`}
    >
      {icon}
      {n}
    </button>
  );
  return (
    <span className="ml-auto flex shrink-0 items-center text-xs whitespace-nowrap text-muted tabular-nums">
      {marks.map((m) => mark({ filter: m.act, n: m.n, icon: <ActivityIcon act={m.act} />, title: labels[m.act], narrow: giveWay[m.act] }))}
      {unread > 0 &&
        mark({
          filter: 'unread',
          n: unread,
          icon: <MessageSquareDot size={14} />,
          title: 'Unread',
          tone: 'text-accent',
          narrow: 'hidden @[13.5rem]:flex',
        })}
    </span>
  );
}

const labels: Record<string, string> = { you: 'Your turn', error: 'Error', working: 'Working' };

/** On a narrow heading the name keeps its room and the marks give way: Working first, then Unread; Needs you and Error stay. */
const giveWay: Record<string, string> = { working: 'hidden @[16rem]:flex' };
