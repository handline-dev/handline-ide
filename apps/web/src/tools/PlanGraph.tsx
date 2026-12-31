// A story's sub-tasks as a graph, zoomed and panned inside its own area; a card opens its task.
import { taskGraph, type GraphNode } from '@handline/app-core/tasks';
import { useTasks } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import type { Task } from '@handline/client';
import { taskOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { FaceName } from '#src/ui/Face.tsx';
import { PanZoom } from '#src/ui/PanZoom.tsx';
import { Covers } from '#src/tools/coversWord.tsx';
import { groupOf, MOST_SUBTASKS, TONE } from '#src/tools/planRows.ts';
import type { Word } from '#src/tools/storyWords.ts';
import { look } from '#src/ui/taskLook.tsx';

type Graph = ReturnType<typeof taskGraph>;

const BOX = { w: 200, h: 96 };
/** The graph's height at 100%, past which it opens fitted. */
const MAX_H = 480;

export function PlanGraph(props: { parent: number; coversOf: (id: number) => number[] | undefined; word: (t: Task) => Word }) {
  const { parent, coversOf, word } = props;
  const me = useMe();
  const kids = [...(useTasks({ parent, all: true, limit: MOST_SUBTASKS }).data?.items ?? [])].sort((a, b) => a.id - b.id);
  const g = taskGraph(kids, { me, closed: true, size: BOX });
  const byId = new Map(kids.map((x) => [x.id, x]));
  return (
    <PanZoom
      w={g.width}
      h={g.height}
      height={Math.min(MAX_H, g.height + 48)}
      className="cursor-grab border-y border-border active:cursor-grabbing"
    >
      <svg width={g.width} height={g.height} className="absolute inset-0 text-muted" aria-hidden>
        <defs>
          <marker id="story-arrow" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="8" markerHeight="8" orient="auto">
            <path d="M0 0 L8 4 L0 8 z" className="fill-muted" />
          </marker>
        </defs>
        {g.edges.map((e) => (
          <path
            key={`${e.from}-${e.to}`}
            d={curve(g, e)}
            fill="none"
            className="stroke-muted"
            strokeWidth={1}
            markerEnd="url(#story-arrow)"
          />
        ))}
      </svg>
      {g.nodes.map((n) => (
        <Node key={n.id} n={n} t={byId.get(n.id)!} covers={coversOf(n.id)} word={word(byId.get(n.id)!)} />
      ))}
    </PanZoom>
  );
}

function Node({ n, t, covers, word }: { n: GraphNode; t: Task; covers?: number[]; word: Word }) {
  const me = useMe();
  const Mark = look(t, me).icon;
  const text = t.state === 'done' ? 'Merged' : word.text;
  return (
    <button
      type="button"
      {...useOpenable(taskOf(n.id))}
      style={{ left: n.x, top: n.y, width: n.w, height: n.h }}
      className={`absolute flex flex-col gap-1 rounded-md border border-border bg-bg p-3 text-left hover:bg-hover/30 ${t.state === 'draft' ? 'border-dashed' : ''}`}
    >
      <span className="flex shrink-0 gap-1.5 text-sm">
        <span className={`flex h-5 shrink-0 items-center ${TONE[groupOf(t, word)]}`} title={text} role="img" aria-label={text}>
          <Mark size={14} />
        </span>
        <span className={`line-clamp-2 min-w-0 ${t.state === 'done' ? 'text-muted' : 'text-fg'}`}>
          <span className="text-muted">T{n.id}</span> {n.title}
        </span>
      </span>
      <span className="mt-auto flex items-center justify-between gap-2">
        <FaceName who={t.to} className="min-w-0 truncate text-xs text-muted" />
        <Covers covers={covers} />
      </span>
    </button>
  );
}

const xOf = (nodes: GraphNode[], id: number) => nodes.find((n) => n.id === id)!.x;

/** An arrow from the bottom of one box to the top of another, as a soft S; past a row it skips, it runs straight where the layout
 *  routed it, between that row's cards. */
function curve({ nodes, edges }: Graph, { from, to, points }: Graph['edges'][number]): string {
  const a = nodes.find((n) => n.id === from)!;
  const b = nodes.find((n) => n.id === to)!;
  // Each arrow leaves its own point on the bottom and lands on its own point on the top, so no two share a stroke.
  const spot = (n: GraphNode, list: number[], id: number) => n.x + (n.w * (list.indexOf(id) + 1)) / (list.length + 1);
  const outs = edges
    .filter((e) => e.from === from)
    .map((e) => e.to)
    .sort((p, q) => xOf(nodes, p) - xOf(nodes, q));
  const ins = edges
    .filter((e) => e.to === to)
    .map((e) => e.from)
    .sort((p, q) => xOf(nodes, p) - xOf(nodes, q));
  let [x, y] = [spot(a, outs, to), a.y + a.h];
  let d = `M${x} ${y}`;
  const bend = (nextX: number, nextY: number) => {
    const m = (y + nextY) / 2;
    d += ` C${x} ${m} ${nextX} ${m} ${nextX} ${nextY}`;
    [x, y] = [nextX, nextY];
  };
  const skipped = [...new Set(nodes.filter((n) => n.y > a.y && n.y < b.y).map((n) => n.y))].sort((p, q) => p - q);
  for (const top of skipped) {
    const middle = top + a.h / 2;
    const at = points.reduce((best, p) => (Math.abs(p.y - middle) < Math.abs(best.y - middle) ? p : best));
    bend(at.x, top);
    y = top + a.h;
    d += ` V${y}`;
  }
  bend(spot(b, ins, from), b.y - 2);
  return d;
}
