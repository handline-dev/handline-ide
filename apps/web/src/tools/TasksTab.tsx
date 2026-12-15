import { TaskRefs } from '#src/ui/TaskRefs.tsx';
import { count } from '#src/format/count.ts';
import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { ListLoading } from '#src/ui/Loading.tsx';
import { useLeaseWaits } from '#src/tools/leaseWait.ts';
import { LeaseChip } from '#src/tools/LeaseChip.tsx';
import { ChevronDown, ChevronRight } from 'lucide-react';
import { Fragment, type ReactNode } from 'react';
import type { Task } from '@handline/client';
import { isPerson } from '@handline/app-core/shared';
import { askedByViewer, foundersTurn, turnChain } from '@handline/app-core/tasks';
import { useGiveBack, useNameOf, useRead, useTasks } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import { ago, useNow } from '#src/format/time.ts';
import { taskOf } from '#src/layout/kinds.tsx';
import { Across, InCluster, type Of } from '#src/connection/clusters.tsx';
import { HereWord } from '#src/connection/ClusterWord.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { Page } from '#src/ui/Page.tsx';
import { useRefs } from '#src/ui/refs.tsx';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';
import { Empty } from '#src/ui/Empty.tsx';
import { failedLine, grouped, look } from '#src/ui/taskLook.tsx';
import { useTabState } from '#src/persist/tabState.ts';
import { DayReport } from '#src/tools/DayReport.tsx';
import { CostAbove, usd } from '#src/tools/taskCost.tsx';
import { NewTaskButton } from '#src/tools/NewTask.tsx';
import { PersonFace } from '#src/settings/PersonFace.tsx';

type Show = 'mine' | 'all' | 'own' | 'holds' | 'draft' | 'closed';

const SHOWS: { key: Show; label: string }[] = [
  { key: 'mine', label: 'Asked by me' },
  { key: 'all', label: 'All' },
  { key: 'own', label: "Agents' own" },
  { key: 'draft', label: 'Drafts' },
  { key: 'closed', label: 'Closed' },
];
/** A tab naming its agent lists all it holds in one, the founder's requests among them, as the papers on its desk count them. */
const NAMED: typeof SHOWS = [{ key: 'holds', label: 'Open' }, ...SHOWS.slice(3)];

/** A request nothing has moved for this long is on hold: folded under the ones in progress. */
const HOLD_MS = 14 * 24 * 60 * 60 * 1000;
const onHold = (t: Task, now: number) => t.state !== 'doing' && !t.turns?.length && now - Date.parse(t.delivered ?? t.created) > HOLD_MS;

const isOpen = (s: Show) => s !== 'draft' && s !== 'closed';

// What a new tab starts with.
const ONLY_ITS_OWN = true;
const HELD_SHOWN = false;

/** The tasks: open ones grouped by what they are doing, drafts, or the closed ones; in an agent's pane, that agent's by default.
 * A row opens the task in this pane. */
/** `named`: the tab names its agent (one's desk in the town opened it), so it lists what that agent holds. */
export function TasksTab({ agent, named = false }: { agent: string | null; named?: boolean }) {
  const [kept, setShow] = useTabState<Show | 'open'>('show', named ? 'holds' : 'mine');
  const show: Show = kept === 'open' ? 'mine' : kept;
  const [only, setOnly] = useTabState('only', ONLY_ITS_OWN);
  const [held, setHeld] = useTabState('held', HELD_SHOWN);
  const owner = agent && only ? agent : undefined;
  const open = isOpen(show);
  const params = show === 'closed' ? { state: 'closed', order: 'closed' as const, owner } : { state: open ? 'open' : show, owner };
  const useListed = () => {
    const q = useTasks(params);
    const asked = useTasks({ state: 'open', owner }).data?.items;
    const read = useRead('people.list', {});
    const people = read.data?.people.filter((p) => !p.removed && p.invited_until === null).length;
    // A board whose people cannot be read lists every request, as one person's does, so none is out of sight.
    return { q, asked, me: useMe(), people: people ?? (read.isError ? 1 : undefined) };
  };
  // The Tasks page lists every cluster's; an agent's pane, its own cluster's.
  return (
    <Across hook={useListed} alone={!!agent} sig={({ q, asked, me, people }) => [q.isPending, q.isError, q.data, asked, me, people]}>
      {(all) => (
        <Tasks
          agent={agent}
          named={named}
          all={all}
          show={show}
          setShow={setShow}
          only={only}
          setOnly={setOnly}
          held={held}
          setHeld={setHeld}
        />
      )}
    </Across>
  );
}

interface Listed {
  q: ReturnType<typeof useTasks>;
  /** The open tasks, whichever tab is shown. */
  asked: Task[] | undefined;
  me: string;
  /** How many people are on the board; undefined until they are read. */
  people: number | undefined;
}
/** The reader of a listed board. */
const viewerOf = ({ me, people }: Listed) => ({ me, alone: people !== undefined && people < 2 });
/** A task, the cluster it is from ('' for this one) and whether its reader asked for it. */
type At = Task & { cluster: string; mine: boolean };

function Tasks({
  agent,
  named,
  all: got,
  show: picked,
  setShow,
  only,
  setOnly,
  held,
  setHeld,
}: {
  agent: string | null;
  named: boolean;
  all: Of<Listed>[];
  show: Show;
  setShow: (s: Show) => void;
  only: boolean;
  setOnly: (b: boolean) => void;
  held: boolean;
  setHeld: (b: boolean) => void;
}) {
  const owner = agent && only ? agent : undefined;
  const nameOf = useNameOf();
  const keep = useKeepPlace(held);
  // With one person on every board there is no one else to ask.
  const show = picked === 'all' && got.every((g) => viewerOf(g.data).alone) ? 'mine' : picked;
  const shared = show === 'all' || got.some((g) => (g.data.people ?? 0) > 1);
  const here = got.find((g) => g.cluster === '')?.data;
  const q = here?.q;
  const several = got.length > 1;
  const merged: At[] = got.flatMap((g) =>
    (g.data.q.data?.items ?? []).map((t) => ({ ...t, cluster: g.cluster, mine: askedByViewer(t, viewerOf(g.data)) })),
  );
  const all = several ? merged.sort((a, b) => (b.done ?? b.created).localeCompare(a.done ?? a.created)) : merged;
  const items = all.filter((t) => (show === 'mine' ? t.mine : show === 'all' ? t.my_request : show === 'own' ? !t.my_request : true));
  const mine = got.flatMap((g) => g.data.asked?.filter((t) => askedByViewer(t, viewerOf(g.data))) ?? []).length;
  const now = useNow(60_000 * 10);
  const requests = show === 'mine' || show === 'all';
  const groups = requests
    ? [{ title: 'Doing', items: items.filter((t) => !onHold(t, now)) }]
    : show === 'own' || show === 'holds'
      ? grouped(items)
      : [{ title: '', items }];
  const hold = requests ? items.filter((t) => onHold(t, now)) : [];
  return (
    <ScrollFade keep={`tasks:${agent ?? ''}`} className="min-h-0 flex-1">
      <Page>
        <div className="flex flex-col gap-5 py-4">
          <div className="flex flex-wrap items-center gap-2">
            {(named ? NAMED : SHOWS.filter((x) => x.key !== 'all' || shared)).map((x) => (
              <Chip key={x.key} on={show === x.key} onClick={() => setShow(x.key)}>
                {x.label}
                {x.key === 'mine' && q?.data && here?.asked ? <span className="ml-1.5 text-accent">{mine}</span> : null}
              </Chip>
            ))}
            {agent && (
              <Chip on={only} onClick={() => setOnly(!only)}>
                Assigned to {nameOf(agent)}
              </Chip>
            )}
            <NewTaskButton agent={agent} onGiven={() => setShow(named ? 'holds' : 'mine')} />
          </div>
          {!agent && show === 'mine' && <DayReport />}
          {(!q || q.isPending) && <ListLoading label="Loading tasks" />}
          {q?.isError && <LoadFailed what="Tasks" retry={q.refetch} error={q.error} busy={q.isFetching} />}
          {q?.data && here?.people !== undefined && !items.length && (
            <Empty text="No tasks here" onClear={owner ? () => setOnly(false) : undefined} />
          )}
          {groups
            .filter((g) => g.items.length)
            .map((g) => (
              <section key={g.title} className="flex flex-col gap-1">
                {g.title && (
                  <h2 className="text-xs font-medium text-muted">
                    {g.title} {g.items.length}
                  </h2>
                )}
                <div className="flex flex-col overflow-hidden rounded-lg border border-border">
                  {g.items.map((t, i) => (
                    <InCluster key={`${t.cluster}/${t.id}`} id={t.cluster} dim>
                      <Row
                        t={t}
                        ruled={i > 0}
                        owner={owner}
                        asker={show === 'all'}
                        word={several && <HereWord />}
                        kids={all.filter((c) => c.cluster === t.cluster && c.parent === t.id).map((c) => c.id)}
                      />
                    </InCluster>
                  ))}
                </div>
              </section>
            ))}
          {hold.length > 0 && (
            <section className="flex flex-col gap-1">
              <button
                type="button"
                {...keep}
                aria-expanded={held}
                onClick={() => setHeld(!held)}
                className="flex w-fit items-center gap-1 rounded-sm text-xs font-medium text-muted hover:bg-hover/30"
              >
                {held ? <ChevronDown size={12} /> : <ChevronRight size={12} />}
                Stale {hold.length}
              </button>
              {held ? (
                <div className="flex flex-col overflow-hidden rounded-lg border border-border">
                  {hold.map((t, i) => (
                    <InCluster key={`${t.cluster}/${t.id}`} id={t.cluster} dim>
                      <Row t={t} ruled={i > 0} owner={owner} asker={show === 'all'} kids={[]} word={several && <HereWord />} />
                    </InCluster>
                  ))}
                </div>
              ) : (
                <p className="truncate text-xs text-muted">{hold.map((t) => `T${t.id} ${t.title}`).join(' · ')} · nothing for two weeks</p>
              )}
            </section>
          )}
        </div>
      </Page>
    </ScrollFade>
  );
}

function Chip({ on, onClick, children }: { on: boolean; onClick: () => void; children: ReactNode }) {
  return (
    <button
      type="button"
      aria-pressed={on}
      onClick={onClick}
      className={`h-7 rounded-md px-2.5 text-sm ${on ? 'bg-selected text-fg' : 'text-muted hover:bg-hover/30'}`}
    >
      {children}
    </button>
  );
}

/** A task as the chat's task cards draw one: its state's square, number and title, and a line under it. */
/** Why it waits, in a few words: on the founder, on tasks by number, on its own open sub-tasks (`kids`, those in the list), or the
 * first clause of the daemon's sentence. */
function waitWords(t: Task, kids: number[]): ReactNode {
  const w = t.waiting;
  if (w?.on === 'founder') return 'Your turn';
  const others = w?.tasks.filter((n) => !kids.includes(n)) ?? [];
  if (others.length) return <TaskRefs lead="Waits on" ids={others} />;
  if (w?.tasks.length) return `${count(w.tasks.length, 'sub-task')} open`;
  const text = w?.text ?? t.block_reason ?? t.hold_reason;
  return text ? text.split(/[,;(]/)[0].trim() : null;
}

/** The person a request is from, in a column of its own at a row's right; a narrow pane shows the face alone. */
function Asker({ person }: { person: string | null | undefined }) {
  const nameOf = useNameOf();
  const me = useMe();
  if (!person) return <span className="mr-3 w-7 shrink-0 @md:w-28" />;
  const name = nameOf(person);
  return (
    <span title={name} className="mr-3 flex w-7 shrink-0 items-center gap-2 text-sm @md:w-28">
      <PersonFace name={name} />
      <span className="sr-only @md:not-sr-only @md:truncate">{isPerson(person, me) ? 'You' : name}</span>
    </span>
  );
}

function Row({
  t,
  ruled,
  owner,
  asker,
  kids,
  word,
}: {
  t: Task;
  ruled: boolean;
  owner?: string;
  /** Says who asked for it. */
  asker: boolean;
  kids: number[];
  word?: ReactNode;
}) {
  const nameOf = useNameOf();
  const me = useMe();
  const back = useGiveBack();
  const s = look(t, me);
  const lease = useLeaseWaits().get(t.id);
  const refs = useRefs();
  const words = waitWords(t, kids);
  const held: ReactNode = lease ? <LeaseChip wait={lease} task={t.id} /> : typeof words === 'string' ? refs(words) : words;
  const yours = foundersTurn(t, me);
  // The assignee is left out while the list is already that agent's.
  const chain = turnChain(t, me, nameOf);
  const ask = yours
    ? t.turns
        ?.at(-1)
        ?.ask?.split('\n')
        .find((l) => l.trim())
    : undefined;
  const detail = ask
    ? [`Your turn: ${ask}`]
    : [
        chain || (owner ? null : `Assigned to ${nameOf(t.to)}`),
        t.priority && `P${t.priority}`,
        held,
        failedLine(t.evidence, t.title),
        t.done ? `Closed ${ago(t.done)}` : `Created ${ago(t.created)}`,
        t.spent_usd != null && !t.above && usd(t.spent_usd),
      ];
  return (
    <div className={`flex items-center hover:bg-hover/30 ${ruled ? 'border-t border-border' : ''}`}>
      <button type="button" {...useOpenable(taskOf(t.id))} className="flex min-w-0 flex-1 gap-2.5 px-3 py-2 text-left text-sm">
        <span className={`mt-0.5 grid size-5 shrink-0 place-items-center rounded-md ${s.tone}`}>
          <s.icon size={12} strokeWidth={3} />
        </span>
        <div className="min-w-0">
          <div className="truncate">
            <span className="mr-1 text-muted">T{t.id}</span>
            <span className={`font-medium ${t.state === 'discarded' ? 'text-muted line-through' : 'text-fg'}`}>{t.title}</span>
          </div>
          <div className="truncate text-xs text-muted">
            {detail.filter(Boolean).map((d, i) => (
              <Fragment key={i}>
                {i > 0 && ' · '}
                {d}
              </Fragment>
            ))}
          </div>
          {!ask && <CostAbove t={t} />}
        </div>
      </button>
      {word && <span className="mr-3 flex min-w-0 shrink items-center">{word}</span>}
      {yours && (
        <button
          type="button"
          disabled={back.pending}
          onClick={() => back.give(t.id)}
          className="mr-3 shrink-0 rounded-md px-2 py-1 text-sm font-medium hover:bg-hover/30 disabled:opacity-40"
        >
          Give back
        </button>
      )}
      {asker && <Asker person={t.requested_by} />}
    </div>
  );
}
