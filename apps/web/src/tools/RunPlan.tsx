// The Run window of a plan's drafts, and a draft's own Run.
import { useTasks, useWrite } from '@handline/app-data';
import type { Task, TaskDetail } from '@handline/client';
import { Play, TriangleAlert } from 'lucide-react';
import { useState } from 'react';
import { useLost } from '#src/connection/lost.ts';
import { MOST_SUBTASKS } from '#src/tools/planRows.ts';
import { DraftRow } from '#src/tools/RunPlanRow.tsx';
import { groupsOf, runPlanOf, startsAfter } from '@handline/app-core/tasks';
import { Button } from '#src/ui/Button.tsx';
import { ModalFrame, openModal } from '#src/ui/modal.tsx';
import { sayRefusal } from '#src/ui/refusal.tsx';

/** A draft's Run, at its page's title: Run is the OK of its plan, so it is the one button. */
export function DraftRun({
  t,
  asked,
}: {
  t: TaskDetail;
  /** A question is open on it: the answer is the one blue button. */ asked: boolean;
}) {
  const { run, pending } = useRun();
  const lost = useLost();
  return (
    <Button
      variant={asked ? 'secondary' : 'primary'}
      icon={<Play />}
      className="shrink-0"
      disabled={lost}
      busy={pending}
      onClick={() => run([t], new Set(t.blocked_by ?? []))}
    >
      Run
    </Button>
  );
}

/** Run drafts: one draft that waits on nothing starts at once; otherwise the Run window shows the order first. */
export function useRun() {
  const queue = useWrite('task.queue');
  /** `story`: the drafts' parent, whose done lines the window shows. */
  const run = (drafts: Task[], open: Set<number>, story?: TaskDetail) => {
    const [only] = drafts;
    if (drafts.length === 1 && !startsAfter(only, open).length) {
      queue.mutate({ tasks: [only.id] }, { onError: sayRefusal });
      return;
    }
    void openModal<boolean>((close) => <RunWindow drafts={drafts} open={open} story={story} close={close} />);
  };
  return { run, pending: queue.isPending };
}

function RunWindow({
  drafts: opened,
  open,
  story,
  close,
}: {
  drafts: Task[];
  open: Set<number>;
  story?: TaskDetail;
  close: (v?: boolean) => void;
}) {
  const queue = useWrite('task.queue');
  const lost = useLost();
  // The window stays up while a draft is asked to change, so each row is read again as the daemon has it.
  const live = useTasks({ parent: story?.id ?? 0, all: true, limit: MOST_SUBTASKS }, { enabled: !!story }).data?.items;
  const drafts = opened.map((d) => live?.find((x) => x.id === d.id) ?? d);
  const [skipped, setSkipped] = useState<Set<number>>(new Set());
  const plan = runPlanOf({ drafts, open, skipped });
  const skip = (id: number) =>
    setSkipped((was) => {
      const next = new Set(was);
      if (!next.delete(id)) next.add(id);
      return next;
    });
  const waits = (d: Task) => Number(startsAfter(d, open).length > 0);
  const go = () =>
    queue.mutate(
      { tasks: plan.runs.map((d) => d.id) },
      {
        onSuccess: () => close(true),
        onError: sayRefusal,
      },
    );
  return (
    <ModalFrame
      title={
        story ? (
          <span className="flex flex-col">
            <span className="text-xs font-normal text-muted">Run this plan</span>
            {story.title}
          </span>
        ) : (
          'Run this plan'
        )
      }
      size="wide"
      footer={
        <>
          <span className="mr-auto self-center text-sm text-muted">
            {plan.now} start now · {plan.wait} wait
            {plan.left > 0 && ` · ${plan.left} left out`}
          </span>
          <Button onClick={() => close()}>Cancel</Button>
          <Button variant="primary" icon={<Play />} autoFocus disabled={lost || !plan.runs.length} busy={queue.isPending} onClick={go}>
            Run {plan.runs.length} tasks
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4 text-sm">
        {groupsOf(drafts, story).map((g) => (
          <section key={g.key}>
            {g.head && (
              <h3
                className={`flex items-baseline gap-1.5 border-b border-border pb-1.5 font-semibold ${g.warn ? 'text-warning-text' : ''}`}
              >
                {g.warn && <TriangleAlert size={14} className="shrink-0 self-center" />}
                <span>{g.head}</span>
                <span className="shrink-0 font-normal text-muted">· {g.drafts.length}</span>
              </h3>
            )}
            <ul>
              {[...g.drafts]
                .sort((a, b) => waits(a) - waits(b))
                .map((d) => (
                  <DraftRow
                    key={d.id}
                    d={d}
                    open={open}
                    state={{ skipped: skipped.has(d.id), leftBehind: plan.leftBehind(d), skip: () => skip(d.id) }}
                  />
                ))}
            </ul>
          </section>
        ))}
      </div>
    </ModalFrame>
  );
}
