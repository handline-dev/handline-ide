// The Plan strip on a task page: every sub-task as a flat row in the order the plan runs, or the graph in their place.
import { TaskRefs } from '#src/ui/TaskRefs.tsx';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { planDrafts } from '@handline/app-core/tasks';
import { useTasks } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import type { Task, TaskDetail } from '@handline/client';
import { Check, ChevronRight, CircleAlert, GripVertical, Network, Play } from 'lucide-react';
import { Fragment, useState, type KeyboardEvent } from 'react';
import { useLost } from '#src/connection/lost.ts';
import { taskOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { useKept } from '@handline/app-react';
import { MOST_SUBTASKS, planHead, planRows, OPEN_UP_TO, type PlanRow } from '#src/tools/planRows.ts';
import { useRun } from '#src/tools/RunPlan.tsx';
import { PlanGraph } from '#src/tools/PlanGraph.tsx';
import { DoneLines, openLines } from '#src/tools/DoneLines.tsx';
import { Covers } from '#src/tools/coversWord.tsx';
import { wordOf, type Word } from '#src/tools/storyWords.ts';
import { Button } from '#src/ui/Button.tsx';
import { Face, FaceName } from '#src/ui/Face.tsx';
import { look, STATE } from '#src/ui/taskLook.tsx';
import type { Work } from '#src/tools/WorkLines.tsx';

const TONE = { merged: 'text-muted', you: 'text-warning-text', working: 'text-success', waiting: 'text-muted', draft: 'text-muted' };
/** A new tab shows the rows, not the graph. */
const GRAPH_FIRST = false;

export function PlanStrip({ t, waited = [], work = [] }: { t: TaskDetail; waited?: number[]; work?: Work[] }) {
  const me = useMe();
  const kids = useTasks({ parent: t.id, all: true, limit: MOST_SUBTASKS }).data?.items ?? [];
  const subOf = new Map(t.subtasks.map((x) => [x.id, x]));
  const { live, drafts, open } = planDrafts(kids);
  const word = (x: Task) => wordOf({ task: x, sub: subOf.get(x.id), me, open });
  const rows = planRows(kids, word);
  const head = planHead(rows);
  const [shown, setShown] = useKept<boolean | null>('plan-open', null);
  const [graph, setGraph] = useKept('plan-graph', GRAPH_FIRST);
  const { run, pending } = useRun();
  const lost = useLost();
  const keep = useKeepPlace(shown);
  if (!live.length) return null;
  const isOpen = shown ?? head.total <= OPEN_UP_TO;
  const unshown = openLines(t);
  const coversOf = (id: number) => subOf.get(id)?.covers;
  const toggleGraph = () => {
    setGraph(!graph);
    setShown(true);
  };
  return (
    <section className="@container flex flex-col border-t border-border">
      <div className="flex h-11 items-center gap-2 text-sm">
        <button
          type="button"
          {...keep}
          aria-expanded={isOpen}
          onClick={() => setShown(!isOpen)}
          className="flex min-w-0 flex-1 items-center gap-2 self-stretch text-left"
        >
          <ChevronRight size={14} className={`shrink-0 text-muted transition-transform ${isOpen ? 'rotate-90' : ''}`} />
          <span className="font-semibold">Plan</span>
          <span className="flex h-1.5 w-28 min-w-6 shrink gap-px overflow-hidden rounded-full bg-border">
            <span className="bg-success" style={{ flex: head.merged }} />
            <span style={{ flex: Math.max(head.total - head.merged, 0) }} />
          </span>
          <span className="shrink-0 text-muted tabular-nums">
            {head.merged}/{head.total}
          </span>
          {unshown > 0 && (
            <span className="flex shrink-0 items-center gap-1 text-warning-text">
              <CircleAlert size={14} />
              {unshown} open
            </span>
          )}
          {!isOpen && head.now && (
            <span className="min-w-0 truncate text-muted">
              · <span className="text-fg">T{head.now.task.id}</span> {head.now.task.title}
              {head.more > 0 && ` · +${head.more}`}
            </span>
          )}
        </button>
        <Button size="sm" variant="ghost" aria-pressed={graph} className="aria-pressed:bg-hover aria-pressed:text-fg" onClick={toggleGraph}>
          <Network size={12} />
          Graph
        </Button>
        {drafts.length > 0 && (
          <Button size="sm" variant="primary" icon={<Play />} busy={pending} disabled={lost} onClick={() => run(drafts, open, t)}>
            Run
          </Button>
        )}
      </div>
      <div className="grid" style={{ gridTemplateRows: isOpen ? '1fr' : '0fr', transition: 'grid-template-rows 200ms ease' }}>
        <div className="min-h-0 overflow-hidden" inert={!isOpen}>
          {t.lines && <DoneLines lines={t.lines} titles={new Map(t.subtasks.map((x) => [x.id, x.title]))} />}
          {graph ? <PlanGraph parent={t.id} coversOf={coversOf} /> : <Rows rows={rows} coversOf={coversOf} waited={waited} work={work} />}
        </div>
      </div>
    </section>
  );
}

/** Up and Down move through the rows, as in a list; Enter opens the one in focus (useOpenable). */
function step(e: KeyboardEvent<HTMLDivElement>) {
  if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
  const all = [...e.currentTarget.querySelectorAll<HTMLElement>('[data-plan-row]')];
  const i = all.indexOf(document.activeElement as HTMLElement);
  const next = all[e.key === 'ArrowDown' ? Math.min(all.length - 1, i + 1) : Math.max(0, i - 1)];
  if (!next) return;
  e.preventDefault();
  next.focus();
}

type CoversOf = (id: number) => number[] | undefined;

function Rows({ rows, coversOf, waited, work }: { rows: PlanRow[]; coversOf: CoversOf; waited: number[]; work: Work[] }) {
  const [mergedOpen, setMergedOpen] = useState(false);
  return (
    <div role="list" onKeyDown={step} className="max-h-150 overflow-y-auto">
      {rows.map((r) =>
        r.kind === 'merged' ? (
          <Fragment key="merged">
            <button
              type="button"
              role="listitem"
              data-plan-row
              aria-expanded={mergedOpen}
              onClick={() => setMergedOpen(!mergedOpen)}
              className="flex h-10 w-full items-center gap-2 border-t border-border text-left text-sm text-muted hover:bg-hover/30 @[40rem]:pl-6"
            >
              <Check size={14} />
              {r.n} merged
              <ChevronRight size={14} className={`transition-transform ${mergedOpen ? 'rotate-90' : ''}`} />
            </button>
            {mergedOpen &&
              r.steps.map((m) => (
                <Row
                  key={m.task.id}
                  t={m.task}
                  word={m.word}
                  tone={TONE.merged}
                  covers={coversOf(m.task.id)}
                  waitedOn={waited.includes(m.task.id)}
                />
              ))}
          </Fragment>
        ) : (
          <Row
            key={r.task.id}
            t={r.task}
            word={r.word}
            tone={TONE[r.group]}
            covers={coversOf(r.task.id)}
            waitedOn={waited.includes(r.task.id)}
            halt={work.find((w) => w.task === r.task.id && (w.mark === 'stopped' || w.mark === 'paused'))}
          />
        ),
      )}
    </div>
  );
}

function Row(props: { t: Task; word: Word; tone: string; covers?: number[]; waitedOn: boolean; halt?: Work }) {
  const { t, word, tone, covers, waitedOn, halt } = props;
  const me = useMe();
  const s = look(t, me);
  const mark = t.state === 'done' ? <Check size={14} /> : <s.icon size={14} />;
  // A task that cannot go on says why where its state word stands.
  const Halt = halt && STATE[halt.mark].icon;
  const state =
    halt && Halt ? (
      <span
        className={`flex shrink-0 items-center gap-1.5 text-xs @[40rem]:w-52 @[40rem]:text-sm ${halt.red ? 'text-danger' : 'text-muted'}`}
      >
        <Halt size={14} />
        <span className="truncate" title={halt.note}>
          {halt.note}
        </span>
      </span>
    ) : (
      <span className={`flex shrink-0 items-center gap-1.5 text-xs @[40rem]:w-52 @[40rem]:text-sm ${tone}`}>
        {mark}
        <span className="truncate">
          {t.state === 'done' ? 'Merged' : word.after ? <TaskRefs lead="Waiting on" ids={word.after} plain /> : word.text}
        </span>
      </span>
    );
  return (
    <button
      type="button"
      role="listitem"
      data-plan-row
      {...useOpenable(taskOf(t.id))}
      className={`group flex w-full flex-col items-start gap-2 border-t border-border py-2 text-left hover:bg-hover/30 @[40rem]:h-10 @[40rem]:flex-row @[40rem]:items-center @[40rem]:py-0 ${waitedOn ? 'rounded-md bg-warning/15' : ''}`}
    >
      <GripVertical size={14} className="hidden shrink-0 cursor-grab text-muted @[40rem]:block" aria-hidden />
      {state}
      <span className="flex min-w-0 flex-1 items-center gap-2 self-stretch">
        <span className="min-w-0 flex-1 truncate text-sm">
          <span className="text-muted">T{t.id}</span> {t.title}
        </span>
        <Covers covers={covers} />
        <span className="flex shrink-0 @[40rem]:hidden">
          <Face who={t.to} />
        </span>
        <span className="hidden shrink-0 text-sm text-muted @[40rem]:flex">
          <FaceName who={t.to} />
        </span>
      </span>
    </button>
  );
}
