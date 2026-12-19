// What the palette lists for the text typed: with none, what was on screen lately; a task number, that task first; then the places
// that answer it, then what search finds, grouped by kind with the words found.
import { SCHEDULE_SENDER, scheduledText } from '@handline/app-core/chat';
import { goMatches, hitGroups, snippetParts, taskNumberOf, day } from '@handline/app-core/shared';
import { saidNo, useNameOf, useRead, useServes, useTask, useTasks } from '@handline/app-data';
import type { SearchHit } from '@handline/client';
import { MessageSquareText, Search } from 'lucide-react';
import { useEffect, useState, type ReactNode } from 'react';
import { iconOf, messageOf, opened, taskOf } from '#src/layout/kinds.tsx';
import { goPage } from '#src/layout/openTab.tsx';
import { tabEntry, usePages, usePlaces, type Entry, type Place } from '#src/palette/places.tsx';
import { useRecent } from '#src/palette/store.ts';
import { showComment } from '#src/tools/TaskTurn.ts';
import { usePreview } from '#src/ui/refs.tsx';

export type Section = { title: string; entries: Entry[]; /** Said under the rows: nothing found, more to find. */ note?: string };

const RECENT_SHOWN = 5;
const TURN_SHOWN = 3;
const TASKS_FOUND = 5;
const HITS = 8;
const DEBOUNCE_MS = 200;

/** `value` once it has stood for a moment, so a read follows the typing and not each key. */
function useSettled<T>(value: T, ms: number): T {
  const [settled, setSettled] = useState(value);
  useEffect(() => {
    const t = setTimeout(() => setSettled(value), ms);
    return () => clearTimeout(t);
  }, [value, ms]);
  return settled;
}

/** One letter finds too much to be worth a read, unless it is a whole word of its own (a Korean or Chinese character). */
const worthSearching = (q: string) => q.length >= 2 || /[^\x20-\x7e]/.test(q);

/** A name or title with the letters typed in bold. */
function Marked({ text, query }: { text: string; query: string }) {
  return snippetParts(text, query).map((p, i) =>
    p.hit ? (
      <b key={i} className="font-semibold">
        {p.text}
      </b>
    ) : (
      p.text
    ),
  );
}

/** A task's number and title; the title is read when it is not given. */
function TaskLabel({ id, title, query = '' }: { id: number; title?: string; query?: string }) {
  const read = useTask(id, { enabled: title === undefined });
  return (
    <>
      <span className="text-muted tabular-nums">T{id}</span> <Marked text={title ?? read.data?.title ?? ''} query={query} />
    </>
  );
}

/** The words found, the match marked. */
function Snippet({ text, query }: { text: string; query: string }) {
  return snippetParts(text, query).map((p, i) =>
    p.hit ? (
      <mark key={i} className="rounded-sm bg-selected text-fg">
        {p.text}
      </mark>
    ) : (
      p.text
    ),
  );
}

/** Brings a comment into view once its task's page has drawn it. */
function showCommentWhenDrawn(comment: number) {
  let tries = 0;
  const look = () => {
    if (document.querySelector(`[data-comment="${comment}"]`)) return showComment(comment);
    if (++tries < 40) setTimeout(look, 100);
  };
  setTimeout(look, 100);
}

const task = (id: number, title: string | undefined, query?: string): Entry => ({
  key: taskOf(id),
  icon: iconOf('tasks'),
  label: <TaskLabel id={id} title={title} query={query} />,
  opens: taskOf(id),
  here: () => goPage(taskOf(id), `T${id}`),
});

/** A recent tab as a row: an agent or a workspace as the place it is, a task with its title beside its number. */
function recentEntry(opens: string, places: Place[], nameOf: (key: string) => string): Entry {
  const id = Number(opened(opens, 'task') ?? 0);
  if (id) return task(id, undefined);
  return places.find((p) => p.kind && p.opens === opens) ?? tabEntry(opens, nameOf);
}

const marked = (p: Place, q: string): Entry => ({ ...p, label: <Marked text={p.label} query={q} /> });

function useHitEntry(query: string): (hit: SearchHit, i: number) => Entry {
  const nameOf = useNameOf();
  const preview = usePreview();
  return (hit, i) => {
    // A message typed on a schedule reads as the chat draws it: under the word Scheduled, without the cron it was typed with.
    const scheduled = hit.from === SCHEDULE_SENDER;
    const note: ReactNode = <Snippet text={preview(scheduled ? scheduledText(hit.snippet) : hit.snippet)} query={query} />;
    const by = scheduled ? 'Scheduled' : hit.from ? nameOf(hit.from) : '';
    const who = by ? `${by} · ${day(hit.at)}` : day(hit.at);
    if (hit.kind === 'task')
      return {
        ...task(hit.task!, hit.title),
        key: `hit:task:${hit.task}`,
        hint: hit.field === 'brief' ? 'in its brief' : hit.field === 'result' ? 'in its result' : undefined,
        note: hit.field === 'title' ? undefined : note,
      };
    if (hit.kind === 'comment')
      return {
        ...task(hit.task!, hit.title),
        key: `hit:comment:${hit.comment}`,
        icon: <MessageSquareText size={14} />,
        hint: who,
        note,
        then: () => showCommentWhenDrawn(hit.comment!),
      };
    // A message that delivers a task is that task's card in the chat: it opens the task. Any other opens with the lines around it.
    const opens = hit.task ? taskOf(hit.task) : messageOf(hit.request!);
    const chat = hit.agent;
    return {
      key: `hit:message:${hit.request ?? i}`,
      icon: iconOf('chat'),
      label: hit.task ? <TaskLabel id={hit.task} title={hit.title} /> : `${chat ? nameOf(chat) : 'A'} chat`,
      hint: who,
      note,
      opens,
      here: () => goPage(opens, hit.task ? `T${hit.task}` : 'Message'),
    };
  };
}

/** The sections for `query`, and whether a search is still on its way. */
export function useSections(query: string): { sections: Section[]; searching: boolean } {
  const q = query.trim();
  const nameOf = useNameOf();
  const recent = useRecent();
  const pages = usePages();
  const places = usePlaces();
  const open = useTasks({ state: 'open' }).data?.items ?? [];
  // The full-text search runs only once its row is chosen, for the text it was chosen with.
  const [deepFor, setDeepFor] = useState<string | null>(null);
  const deep = deepFor !== null && deepFor === q;
  const settled = useSettled(q, DEBOUNCE_MS);
  const served = useServes('search').served;
  const on = deep && served && worthSearching(settled);
  const found = useRead('search', { query: settled, limit: HITS }, { enabled: on, keepRows: true });
  const hitEntry = useHitEntry(settled);
  // A number that names no task says so in place of its row.
  const typed = taskNumberOf(q);
  const lookedUp = taskNumberOf(settled);
  const named = useTask(lookedUp ?? 0, { enabled: lookedUp !== null });

  if (!q) {
    const lately = recent.slice(0, RECENT_SHOWN).map((o) => recentEntry(o, places, nameOf));
    const turn = open.filter((t) => t.waiting?.on === 'founder').sort((a, b) => b.id - a.id);
    // A page listed as recent is not listed again under it.
    const rest = pages.filter((p) => !lately.some((l) => l.opens === p.opens));
    return {
      sections: [
        ...(lately.length ? [{ title: 'Recent', entries: lately }] : []),
        ...(turn.length
          ? [{ title: `Your turn · ${turn.length}`, entries: turn.slice(0, TURN_SHOWN).map((t) => task(t.id, t.title)) }]
          : []),
        { title: 'Go to', entries: rest },
      ],
      searching: false,
    };
  }
  const sections: Section[] = [];
  const add = (title: string, entries: Entry[]) => entries.length && sections.push({ title, entries });
  const ofKind = (kind: Place['kind']) => places.filter((p) => p.kind === kind);
  const agents = goMatches(ofKind('agent'), q);
  const workspaces = goMatches(ofKind('workspace'), q);
  const others = ofKind(undefined);
  add(
    'Agents',
    agents.map((p) => marked(p, q)),
  );
  add(
    'Workspaces',
    workspaces.map((p) => marked(p, q)),
  );
  const tasks: Entry[] = [];
  const notes: string[] = [];
  if (typed !== null) {
    const known = typed === lookedUp;
    if (known && saidNo(named)) notes.push(`No task T${typed}`);
    else tasks.push(task(typed, known ? (named.data?.title ?? '') : ''));
  }
  const folded = q.toLowerCase();
  for (const t of open) {
    if (tasks.length >= TASKS_FOUND) break;
    if (t.id !== typed && t.title.toLowerCase().includes(folded)) tasks.push(task(t.id, t.title, q));
  }
  if (tasks.length || notes.length) sections.push({ title: 'Tasks', entries: tasks, note: notes[0] });
  add('Go to', goMatches(others, q));
  if (!deep) {
    const row: Entry = {
      key: 'search',
      icon: <Search size={14} />,
      label: <span className="text-muted">Search messages and comments for “{q}”</span>,
      opens: null,
      stays: true,
      here: () => setDeepFor(q),
    };
    // Under the last section, with no heading of its own.
    const last = sections.at(-1);
    if (last) sections[sections.length - 1] = { ...last, entries: [...last.entries, row] };
    else sections.push({ title: 'Search', entries: [row] });
    return { sections, searching: false };
  }
  // Said of an empty search only when nothing else answered, or it reads as that one's failure.
  const alone = !sections.length;
  // The hits shown are those of the text last read: while the next read is on its way they stay, under the same headings.
  const current = on && settled === q && !found.isPlaceholderData;
  const hits = on ? (found.data?.hits ?? []) : [];
  // Hits on a task's text follow the tasks found by title, so they read as more of them.
  for (const g of hitGroups(hits)) sections.push({ title: g.kind === 'task' ? 'More tasks' : g.title, entries: g.hits.map(hitEntry) });
  const searching = worthSearching(q) && served && (!current || found.isFetching);
  const said = (note: string) => sections.push({ title: 'Search', entries: [], note });
  if (!served) said('Search needs a newer Handline');
  else if (!worthSearching(q)) {
    if (alone) said('Type one more letter');
  } else if (current && found.isError) said("Couldn't search");
  else if (current && found.data && !hits.length) {
    if (alone) said(`Nothing holds “${q}”`);
  } else if (current && found.data?.more) said('More · type more to narrow');
  return { sections, searching };
}
