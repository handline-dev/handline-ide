// The Run window of a plan's drafts, and a draft's own Run.
import { Linked } from '#src/ui/Markdown.tsx';
import { useWrite } from '@handline/app-data';
import type { Task, TaskDetail } from '@handline/client';
import { Play, TriangleAlert } from 'lucide-react';
import { useLost } from '#src/connection/lost.ts';
import { startsAfter } from '#src/tools/storyWords.ts';
import { FaceName } from '#src/ui/Face.tsx';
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

type Group = { key: string; head: string | null; warn?: boolean; drafts: Task[] };

/** The drafts under the first story line each covers, in the lines' order; those covering none last; one plain list with no lines. */
function groupsOf(drafts: Task[], story: TaskDetail | undefined): Group[] {
  if (!story?.lines?.length) return [{ key: 'all', head: null, drafts }];
  const coversOf = (id: number) => story.subtasks.find((x) => x.id === id)?.covers ?? [];
  const groups: Group[] = story.lines.map((l) => ({
    key: `line-${l.n}`,
    head: l.text,
    drafts: drafts.filter((d) => coversOf(d.id)[0] === l.n),
  }));
  const placed = new Set(groups.flatMap((g) => g.drafts.map((d) => d.id)));
  groups.push({ key: 'none', head: 'Serves no goal of the story', warn: true, drafts: drafts.filter((d) => !placed.has(d.id)) });
  return groups.filter((g) => g.drafts.length);
}

function DraftRow({ d, open }: { d: Task; open: Set<number> }) {
  const after = startsAfter(d, open);
  return (
    <li className="flex items-center gap-3 border-b border-border py-2 last:border-b-0">
      <span className="w-14 shrink-0 text-muted tabular-nums">T{d.id}</span>
      <span className="min-w-0 flex-1">{d.title}</span>
      <FaceName who={d.to} className="w-36 shrink-0" />
      <span className={`w-28 shrink-0 text-right ${after.length ? 'text-muted' : 'text-success'}`}>
        {after.length ? (
          <>
            after <Linked text={`T${after[0]}`} />
            {after.length > 1 && ` +${after.length - 1}`}
          </>
        ) : (
          'Now'
        )}
      </span>
    </li>
  );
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
  const queue = useWrite('task.queue');
  const lost = useLost();
  const now = drafts.filter((d) => !startsAfter(d, open).length).length;
  const waits = (d: Task) => Number(startsAfter(d, open).length > 0);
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
            {now} start now · {drafts.length - now} wait
          </span>
          <Button onClick={() => close()}>Cancel</Button>
          <Button variant="primary" icon={<Play />} autoFocus disabled={lost} busy={queue.isPending} onClick={go}>
            Run {drafts.length} tasks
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
                  <DraftRow key={d.id} d={d} open={open} />
                ))}
            </ul>
          </section>
        ))}
      </div>
    </ModalFrame>
  );
}
