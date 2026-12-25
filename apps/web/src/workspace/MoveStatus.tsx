// A move under way, outside its window: the status bar's item, the workspace row's spinner with its percent and bar, and the watch that
// keeps each stage's count and says how a move ended when its window is closed.
import { useRead } from '@handline/app-data';
import type { Workspace } from '@handline/client';
import { CircleAlert } from 'lucide-react';
import { useEffect } from 'react';
import { Spinner } from '#src/ui/Loading.tsx';
import { toast } from '#src/ui/toast.tsx';
import { openMoveWindow } from '#src/workspace/MoveTo.tsx';
import { clearRun, moveRunOf, moveWindowOpen, noteMoving, percentOf, useMoveRun } from '#src/workspace/moveRun.ts';

/** Workspaces whose failed move has its toast up. */
const told = new Set<string>();

/** The moves under way, from the workspace list. */
function useMoves(): Workspace[] {
  return (useRead('workspaces.list', {}).data?.workspaces ?? []).filter((w) => w.moving);
}

/** Records the stage counts of this app's moves, and toasts the end of one whose window is closed. */
export function useMoveWatch() {
  const all = useRead('workspaces.list', {}).data?.workspaces;
  useEffect(() => {
    for (const w of all ?? []) {
      if (w.moving) noteMoving(w.key, w.moving);
      const run = moveRunOf(w.key);
      if (!run) told.delete(w.key);
      if (!run || w.moving || run.phase === 'running' || moveWindowOpen(w.key)) continue;
      if (run.phase === 'done') {
        toast(`${run.name} moved to ${run.toName}`);
        clearRun(w.key);
      } else if (!told.has(w.key)) {
        // The reason stays in the run for its window; Details opens it, and closing that window clears the run.
        told.add(w.key);
        const key = w.key;
        toast(`${run.name} did not move`, {
          tone: 'warning',
          ms: null,
          action: {
            label: 'Details',
            icon: <CircleAlert size={14} />,
            run: () => {
              told.delete(key);
              openMoveWindow(key);
            },
          },
        });
      }
    }
  }, [all]);
}

/** The status bar's item: the move's name, its bar and percent; pressing it opens the window. */
export function MoveItem() {
  useMoveWatch();
  const w = useMoves()[0];
  if (!w?.moving) return null;
  const pct = percentOf(w.moving);
  return (
    <button
      type="button"
      onClick={() => openMoveWindow(w.key)}
      className="flex h-5 items-center gap-2 rounded-md border border-border px-2 tabular-nums"
    >
      <Spinner size={12} className="text-accent" />
      {`Moving ${w.name}`}
      {pct !== null && (
        <>
          <span className="h-1 w-16 overflow-hidden rounded-full bg-border">
            <span className="block h-full bg-accent" style={{ width: `${pct}%` }} />
          </span>
          <span className="text-fg">{pct}%</span>
        </>
      )}
    </button>
  );
}

/** At the workspace heading's right: a spinner and the percent, pressing opens the window. */
export function MovingWord({ ws }: { ws: Workspace }) {
  useMoveRun(ws.key);
  if (!ws.moving) return null;
  const pct = percentOf(ws.moving);
  return (
    <button
      type="button"
      onClick={() => openMoveWindow(ws.key)}
      className="flex shrink-0 items-center gap-1.5 text-xs text-accent tabular-nums"
    >
      <Spinner size={12} label="Moving" />
      {pct !== null && `${pct}%`}
    </button>
  );
}

/** A failed move's last record, held on the workspace until its next try: undismissed, failed, and not running. */
export const failedMove = (ws: Workspace) =>
  !ws.moving && ws.last_action?.kind === 'move' && ws.last_action.state === 'failed' ? ws.last_action : undefined;

/** At the workspace heading's right: a red ! for a move that did not finish; pressing opens the Move window on it. */
export function MoveFailedMark({ ws }: { ws: Workspace }) {
  if (!failedMove(ws)) return null;
  return (
    <button type="button" onClick={() => openMoveWindow(ws.key)} className="shrink-0 text-danger" aria-label="Didn't move">
      <CircleAlert size={14} />
    </button>
  );
}

/** Under the heading, the failed move's short reason; pressing opens the Move window. */
export function MoveFailedLine({ ws }: { ws: Workspace }) {
  const failed = failedMove(ws);
  if (!failed) return null;
  return (
    <button type="button" onClick={() => openMoveWindow(ws.key)} className="block w-full truncate px-4 pb-1 text-left text-xs text-muted">
      {`Didn't move · ${failed.said}`}
    </button>
  );
}

/** The thin bar on a moving workspace heading's bottom edge; it adds no height, so the rows below keep their place. */
export function MovingBar({ ws }: { ws: Workspace }) {
  const pct = ws.moving ? percentOf(ws.moving) : null;
  if (pct === null) return null;
  return (
    <div className="mx-2 -my-px h-0.5 overflow-hidden rounded-full bg-border">
      <div className="h-full bg-accent" style={{ width: `${pct}%` }} />
    </div>
  );
}
