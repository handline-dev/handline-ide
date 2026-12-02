// The founder's unread view: a button on the agents' heading with how many agents wrote to them unread, which swaps the sidebar's
// sections for a flat list of those agents (NavPrefs.unread_only, kept by the daemon across the founder's devices); and a folded
// workspace's marks, so what waits inside shows without unfolding it.
import { Linked } from '#src/ui/Markdown.tsx';
import { byWorkspace, foldMarks, unreadAgents, unreadCount } from '@handline/app-core';
import { useAgents, useDirectory, useNameOf, useNav } from '@handline/app-data';
import type { AgentView } from '@handline/client';
import { MessageSquareDot } from 'lucide-react';
import { useEffect, useState } from 'react';
import { activityOf, holdLine, type Activity } from '#src/layout/agentList.ts';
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
  const names = new Map(byWorkspace(useDirectory(), agents).flatMap((g) => g.agents.map((a) => [a.key, g.workspace?.name] as const)));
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
          icon={<ActivityIcon act={activityOf(a)} />}
          selected={selected?.(a.key) ?? false}
          onShow={() => onSelect(a.key)}
          note={holdLine(a) ? <Linked text={holdLine(a)!} /> : noteOf(a)}
          unread={a.founder_unread ?? 0}
        />
      ))}
    </div>
  );
}

const noteOf = (a: AgentView) => a.last_to_founder?.text.replace(/\s+/g, ' ').trim();

/** A workspace's marks at the right of its header: each state's agent-row icon with its count, then unread; none at zero. */
export function FoldMarks({ agents }: { agents: AgentView[] }) {
  const marks = foldMarks(agents.map((a) => activityOf(a) as Activity));
  const unread = unreadCount(agents);
  if (!marks.length && !unread) return null;
  return (
    <span className="ml-auto flex min-w-0 items-center gap-2.5 text-xs whitespace-nowrap text-muted tabular-nums">
      {marks.map((m) => (
        <span key={m.act} className="flex items-center gap-1">
          <ActivityIcon act={m.act} />
          {m.n}
        </span>
      ))}
      {unread > 0 && (
        <span title="Unread" className="flex items-center gap-1 text-accent">
          <MessageSquareDot size={14} />
          {unread}
        </span>
      )}
    </span>
  );
}
