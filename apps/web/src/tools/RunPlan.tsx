// The Run window of a plan's drafts, and a draft's own Run.
import { Linked } from '#src/ui/Markdown.tsx';
import { useNameOf, useWrite } from '@handline/app-data';
import type { Task, TaskDetail } from '@handline/client';
import { Play } from 'lucide-react';
import { startsAfter } from '#src/tools/storyWords.ts';
import { DoneLines } from '#src/tools/DoneLines.tsx';
import { Covers } from '#src/tools/coversWord.tsx';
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
  return (
    <Button
      variant={asked ? 'secondary' : 'primary'}
      icon={<Play />}
      className="shrink-0"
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
  drafts,
  open,
  story,
  close,
}: {
  drafts: Task[];
  open: Set<number>;
  story?: TaskDetail;
  close: (v?: boolean) => void;
}) {
  const coversOf = (id: number) => story?.subtasks.find((x) => x.id === id)?.covers;
  const nameOf = useNameOf();
  const queue = useWrite('task.queue');
  const now = drafts.filter((d) => !startsAfter(d, open).length).length;
  const go = () =>
    queue.mutate(
      { tasks: drafts.map((d) => d.id) },
      {
        onSuccess: () => close(true),
        onError: sayRefusal,
      },
    );
  return (
    <ModalFrame
      title="Run this plan"
      size="wide"
      footer={
        <>
          <span className="mr-auto self-center text-sm text-muted">
            {now} start now · {drafts.length - now} wait
          </span>
          <Button onClick={() => close()}>Cancel</Button>
          <Button variant="primary" icon={<Play />} autoFocus busy={queue.isPending} onClick={go}>
            Run {drafts.length} tasks
          </Button>
        </>
      }
    >
      <table className="w-full table-fixed text-sm">
        <thead className="text-left text-xs text-muted">
          <tr className="border-b border-border">
            <th className="py-2 font-normal">Task</th>
            <th className="w-36 py-2 font-normal">Goes to</th>
            <th className="w-36 py-2 font-normal">Starts</th>
            {story?.lines && <th className="w-40 py-2 font-normal">Covers</th>}
          </tr>
        </thead>
        <tbody>
          {[...drafts]
            .sort((a, b) => Number(startsAfter(a, open).length > 0) - Number(startsAfter(b, open).length > 0))
            .map((d) => {
              const after = startsAfter(d, open);
              return (
                <tr key={d.id} className="border-b border-border">
                  <td className="truncate py-2 pr-3" title={d.title}>
                    <span className="mr-1.5 text-muted">T{d.id}</span>
                    {d.title}
                  </td>
                  <td className="truncate py-2 pr-3">{nameOf(d.to)}</td>
                  <td className={`truncate py-2 pr-3 ${after.length ? 'text-muted' : ''}`}>
                    {after.length ? (
                      <>
                        after <Linked text={`T${after[0]}`} />
                        {after.length > 1 && ` +${after.length - 1}`}
                      </>
                    ) : (
                      'now'
                    )}
                  </td>
                  {story?.lines && (
                    <td className="py-2">
                      <Covers covers={coversOf(d.id)} />
                    </td>
                  )}
                </tr>
              );
            })}
        </tbody>
      </table>
      {story?.lines && (
        <div className="mt-4">
          <DoneLines lines={story.lines} titles={new Map(story.subtasks.map((x) => [x.id, x.title]))} evidence={false} />
        </div>
      )}
    </ModalFrame>
  );
}
