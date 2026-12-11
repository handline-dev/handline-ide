// Arranging an office: the bar's Editing mark, Undo, Reset and Done; on the floor the piece picked and where what is carried would stand,
// green where it fits and red with why not; over the picked piece its name and Remove. What to put in is ArrangeTray.tsx.
import { useOfficeReset } from '@handline/app-data';
import { useHello } from '@handline/app-react';
import { Check, CircleAlert, Move, Pencil, RotateCcw, Trash2, Undo2 } from 'lucide-react';
import type { ReactNode } from 'react';
import { desksOf, footprintOf, kindOf, labelOf, type Rect } from '#src/town/arrange.ts';
import { useKindPictures } from '#src/town/kindPictures.ts';
import type { OfficeLayout } from '#src/town/offer.ts';
import { InBar } from '#src/town/TownBar.tsx';
import type { Arranging } from '#src/town/useArrange.ts';
import { Button } from '#src/ui/Button.tsx';
import { choose } from '#src/ui/choose.tsx';

type ToPixel = (x: number, y: number, z: number) => [number, number];

/** How high over the floor the picked piece's bar stands, in metres: above a desk's screen. */
const OVER_M = 1.4;

/** The bar while arranging: the mark on the left, the actions on the right. */
export function ArrangeBar({
  a,
  workspace,
  layout,
  people,
  history,
  onDone,
}: {
  a: Arranging;
  workspace: string;
  layout: OfficeLayout;
  people: number;
  /** The History button. */
  history: ReactNode;
  onDone: () => void;
}) {
  const owner = useHello()?.role === 'owner';
  const reset = useOfficeReset(workspace);
  const askReset = () =>
    void choose({
      title: 'Reset office',
      choices: [{ value: true, label: 'Reset', variant: 'danger' }],
      run: async () => {
        await reset.mutateAsync({ workspace });
        a.forget();
      },
    });
  return (
    <>
      <InBar side="left">
        <span className="flex h-6 items-center gap-1 rounded-md bg-accent/10 px-2 text-xs font-medium text-accent">
          <Pencil size={12} />
          Editing
        </span>
        <span className="text-xs whitespace-nowrap text-muted">
          Desks {desksOf(layout)} · People {people}
        </span>
      </InBar>
      <InBar side="right">
        <Button size="sm" icon={<Undo2 />} disabled={!a.canUndo} busy={a.undoing} onClick={a.undo}>
          Undo
        </Button>
        {history}
        {owner && (
          <Button size="sm" icon={<RotateCcw />} onClick={askReset}>
            Reset
          </Button>
        )}
        <Button size="sm" variant="primary" icon={<Check />} onClick={onDone}>
          Done
        </Button>
      </InBar>
    </>
  );
}

const cornersOf = (r: Rect, toPixel: ToPixel) =>
  [
    [r.x0, r.z0],
    [r.x1, r.z0],
    [r.x1, r.z1],
    [r.x0, r.z1],
  ]
    .map(([x, z]) => toPixel(x, 0, z).join(','))
    .join(' ');

/** On the floor, in the picture's pixels: the picked piece's footprint, and where what is carried would stand, a kind from the tray as it
 *  would look there, also once put down until the picture has it: `drawn`, the pieces in it. */
export function ArrangeFloor({
  a,
  layout,
  drawn,
  toPixel,
}: {
  a: Arranging;
  layout: OfficeLayout;
  drawn: ReadonlyMap<string, unknown>;
  toPixel: ToPixel;
}) {
  const picked = !a.carried && layout.pieces.find((p) => p.id === a.picked);
  const refused = !!a.fit?.why;
  const pictures = useKindPictures();
  const put = layout.pieces.filter((p) => !drawn.has(p.id)).map((p) => ({ key: p.id, kind: kindOf(p), at: footprintOf(layout, p) }));
  if (a.ghost && a.carried && 'kind' in a.carried) put.push({ key: 'carried', kind: a.carried.kind, at: a.ghost });
  // Asked and not yet answered, it is neither green nor red.
  const tone = !a.fit ? 'fill-accent/15 stroke-accent' : refused ? 'fill-danger/30 stroke-danger' : 'fill-success/30 stroke-success';
  return (
    <g className="pointer-events-none">
      {picked && (
        <polygon
          points={cornersOf(footprintOf(layout, picked), toPixel)}
          className="fill-accent/15 stroke-accent"
          strokeWidth={2}
          vectorEffect="non-scaling-stroke"
        />
      )}
      {put.map(({ key, kind, at }) => {
        const picture = kind && pictures?.get(kind.id)?.floor;
        const front = toPixel((at.x0 + at.x1) / 2, 0, at.z1);
        return (
          picture && (
            <image
              key={key}
              href={picture.src}
              x={Math.round(front[0] - picture.at[0])}
              y={Math.round(front[1] - picture.at[1])}
              width={picture.w}
              height={picture.h}
              style={{ imageRendering: 'pixelated' }}
            />
          )
        );
      })}
      {a.ghost && (
        <polygon
          points={cornersOf(a.ghost, toPixel)}
          className={tone}
          strokeWidth={2}
          strokeDasharray={refused ? '4 3' : undefined}
          vectorEffect="non-scaling-stroke"
        />
      )}
    </g>
  );
}

/** Over the floor, in page pixels `scale` to a picture pixel: the picked piece's name and Remove above it, or under what is carried why it
 *  does not fit. */
export function ArrangeOver({ a, layout, toPixel, scale }: { a: Arranging; layout: OfficeLayout; toPixel: ToPixel; scale: number }) {
  const picked = !a.carried && layout.pieces.find((p) => p.id === a.picked);
  const at = (x: number, z: number, y = 0) => toPixel(x, y, z).map((v) => v * scale);
  if (a.ghost && a.fit?.why) {
    const [x, y] = at((a.ghost.x0 + a.ghost.x1) / 2, a.ghost.z1);
    return (
      <div
        className="pointer-events-none absolute flex -translate-x-1/2 translate-y-1.5 items-center gap-1.5 rounded-md border border-danger/40 bg-bg px-2 py-1 text-xs whitespace-nowrap text-danger"
        style={{ left: x, top: y }}
      >
        <CircleAlert size={12} />
        {a.fit.why}
      </div>
    );
  }
  if (!picked) return null;
  const r = footprintOf(layout, picked);
  // Over the piece's top: what stands on the floor reaches up from its footprint.
  const [x, y] = at((r.x0 + r.x1) / 2, r.z0, OVER_M);
  return (
    <div
      data-no-walk
      className="absolute flex -translate-x-1/2 -translate-y-full items-center gap-1 rounded-md border border-border bg-bg p-1 text-xs"
      style={{ left: x, top: y - 6 }}
    >
      <span className="flex items-center gap-1.5 px-1.5 font-medium">
        <Move size={12} className="text-muted" />
        {labelOf(picked.kind)}
      </span>
      {a.removable(picked.id) && (
        <Button size="sm" variant="ghost" className="text-danger" icon={<Trash2 />} onClick={() => a.remove(picked.id)}>
          Remove
        </Button>
      )}
    </div>
  );
}
