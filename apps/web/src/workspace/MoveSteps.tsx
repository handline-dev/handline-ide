// The Move window while a move runs, and after one failed: its four stages from the start, the one under way with its true count and a bar.
import { Check, CircleAlert } from 'lucide-react';
import { AnimatePresence } from 'framer-motion';
import type { ReactNode } from 'react';
import { AgentStack } from '#src/usage/AgentStack.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Grow } from '#src/ui/Grow.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { STAGES, type MoveRun, type Moving, type Stage } from '#src/workspace/moveRun.ts';

type Count = { done: number; total: number };

const LABEL: Record<Stage, string> = {
  wait: 'Wait for agents’ turns to end',
  stop: 'Stop agents and write handoffs',
  clone: 'Clone from GitHub', // copy-ok: the agreed stage name
  send: 'Send local changes',
  place: 'Put in place',
};
const SUB: Partial<Record<Stage, string>> = { send: 'Unpushed commits, uncommitted files' };

const plural = (n: number, one: string) => `${n} ${one}${n === 1 ? '' : 's'}`;

/** Bytes in the total's unit: whole megabytes, or gigabytes with one decimal from 1 GB. */
function sizes(total: number) {
  const gb = total >= 1e9;
  const n = (b: number) => (gb ? (b / 1e9).toFixed(1) : String(Math.round(b / 1e6)));
  return { n, unit: gb ? 'GB' : 'MB' };
}

/** What the stage's count says: under way as done of total, over as its total. */
function countText(stage: Stage, c: Count | undefined, { over }: { over: boolean }): string | undefined {
  if (!c || c.total <= 0) return undefined;
  const of = `${c.done} of ${c.total}`;
  switch (stage) {
    case 'wait':
    case 'stop':
      return over ? `${c.total} of ${c.total}` : of;
    case 'clone':
      return over ? plural(c.total, 'folder') : `${of} ${c.total === 1 ? 'folder' : 'folders'}`;
    case 'send': {
      const { n, unit } = sizes(c.total);
      return over ? `${n(c.total)} ${unit}` : `${n(c.done)} of ${n(c.total)} ${unit}`;
    }
    case 'place':
      return over ? plural(c.total, 'worktree') : `${of} ${c.total === 1 ? 'worktree' : 'worktrees'}`;
  }
}

export function Mark({ state }: { state: 'over' | 'now' | 'next' | 'failed' }) {
  const box = 'grid size-4 shrink-0 place-items-center';
  if (state === 'over') return <Check size={16} className="shrink-0 text-success" aria-label="Done" />;
  if (state === 'failed') return <CircleAlert size={16} className="shrink-0 text-danger" aria-label="Stopped" />;
  if (state === 'now') return <Spinner size={16} className="shrink-0 text-accent" label="Under way" />;
  return (
    <span className={box} aria-label="Waiting">
      <span className="size-1.5 rounded-full bg-muted/60" />
    </span>
  );
}

function Step({
  stage,
  state,
  count,
  sub,
  bar,
  children,
}: {
  stage: Stage;
  state: 'over' | 'now' | 'next' | 'failed';
  count?: string;
  sub?: ReactNode;
  /** Share 0..100 of a bar under the label; none draws no bar. */
  bar?: number;
  children?: ReactNode;
}) {
  return (
    <li data-stage={stage} data-state={state} className="flex gap-3">
      <span className="flex h-5 items-center">
        <Mark state={state} />
      </span>
      <div className="flex min-w-0 flex-1 flex-col gap-1.5">
        <div className={`flex items-center justify-between gap-3 ${state === 'next' ? 'text-muted' : 'text-fg'}`}>
          <span>{LABEL[stage]}</span>
          {count && <span className="shrink-0 text-right text-xs text-muted tabular-nums">{count}</span>}
        </div>
        {/* The dialog grows and shrinks smoothly around a bar or sub-line that comes or goes. */}
        <AnimatePresence initial={false}>
          {state !== 'failed' && (bar !== undefined || sub) && (
            <Grow key="under" appear={false} className="flex flex-col gap-2">
              {bar !== undefined && (
                <div
                  className="h-2 shrink-0 overflow-hidden rounded-full bg-border"
                  role="progressbar"
                  aria-valuenow={bar}
                  aria-valuemin={0}
                  aria-valuemax={100}
                >
                  <div className="h-full rounded-full bg-accent" style={{ width: `${bar}%` }} />
                </div>
              )}
              {sub && <div className="text-xs text-muted">{sub}</div>}
            </Grow>
          )}
        </AnimatePresence>
        {children}
      </div>
    </li>
  );
}

/** Under the wait bar: the agents still in a turn as faces, and Move now at the line's end. */
function WaitLine({ names, onMoveNow }: { names: string[]; onMoveNow?: { go: () => void; busy: boolean } }) {
  if (!names.length) return undefined;
  return (
    <div className="flex flex-col gap-2 px-1 py-1 text-sm">
      <div className="flex items-center gap-2">
        <span className="flex shrink-0 pr-1">
          <AgentStack ordered={names.map((key) => ({ key, sessions: 1, working: 1 }))} />
        </span>
        <span className="text-muted">{`Still working: ${names.join(', ')}`}</span>
      </div>
      {onMoveNow && (
        <div className="flex items-center justify-between gap-3">
          <span className="text-xs text-muted">They stop and write a handoff</span>
          <Button size="sm" busy={onMoveNow.busy} onClick={onMoveNow.go}>
            Move now
          </Button>
        </div>
      )}
    </div>
  );
}

/** The line under the stage under way. */
function subOf(stage: Stage, names: string[], onMoveNow?: { go: () => void; busy: boolean }): ReactNode {
  if (stage !== 'wait') return SUB[stage];
  return <WaitLine names={names} onMoveNow={onMoveNow} />;
}

/** The stages of a move to `run.toName`. `moving` is the daemon's field while it runs; absent once the move failed, when the run's last
 * stage is the one it stopped at. A stage the move never reached and one passed with no count are left out. */
export function MoveSteps({
  run,
  moving,
  failed,
  onMoveNow,
}: {
  run?: MoveRun;
  moving?: Moving;
  failed?: boolean;
  onMoveNow?: { go: () => void; busy: boolean };
}) {
  const here = failed ? (run?.at ?? 'wait') : (moving?.stage ?? 'wait');
  const at = STAGES.indexOf(here);
  const known = run?.seen ?? {};
  const countOf = (stage: Stage): Count | undefined => (moving?.stage === stage ? moving : known[stage]);
  return (
    <ul className="flex flex-col gap-3 pb-1">
      {STAGES.map((stage, i) => {
        const c = countOf(stage);
        // A stage the move passed without a count had nothing to do, when this window saw the move from its start.
        if (i < at && !c && run && stage !== 'wait') return null;
        if (failed && i > at) return null;
        const state = i < at ? 'over' : i > at ? 'next' : failed ? 'failed' : 'now';
        if (state === 'failed')
          return (
            <Step
              key={stage}
              stage={stage}
              state="failed"
              count={c && c.total > 0 ? `stopped at ${countText(stage, c, { over: false })}` : 'stopped'}
            />
          );
        const share = c && c.total > 0 ? Math.min(100, (c.done / c.total) * 100) : 0;
        const wait = stage === 'wait' && state === 'now';
        const names = wait ? (moving?.waiting ?? []) : [];
        return (
          <Step
            key={stage}
            stage={stage}
            state={state}
            count={state === 'next' ? undefined : countText(stage, c, { over: state === 'over' })}
            bar={state === 'now' ? share : undefined}
            sub={state === 'now' ? subOf(stage, names, onMoveNow) : undefined}
          />
        );
      })}
    </ul>
  );
}
