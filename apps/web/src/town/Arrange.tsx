// Arranging an office, on its floor: the picked piece outlined with its corners and over it a bar with its name, Rotate and Delete; where what is
// carried would stand, green where it fits and red with why not. The panel with what to put in is ArrangePanel.tsx.
import { CircleAlert, RotateCwSquare, Trash2 } from 'lucide-react';
import { useState } from 'react';
import { footprintOf, kindOf, labelOf, type Rect } from '#src/town/arrange.ts';
import { useKindPictures } from '#src/town/kindPictures.ts';
import type { OfficeLayout } from '#src/town/offer.ts';
import type { Box } from '#src/town/people.ts';
import { boxAround } from '#src/town/projected.ts';
import type { Arranging } from '#src/town/useArrange.ts';
import { Layer } from '#src/town/Layer.tsx';
import type { Drawn } from '#src/town/office.ts';
import { IconButton } from '#src/ui/IconButton.tsx';

export type ToPixel = (x: number, y: number, z: number) => [number, number];

/** How big a corner of the picked piece's outline is, in screen pixels. */
const HANDLE = 7;

type Over = { a: Arranging; layout: OfficeLayout; tall: ReadonlyMap<string, number>; toPixel: ToPixel };

/** The box in picture pixels round the picked piece: its footprint up to how tall it is drawn (`tall`, in metres). */
function pickedBox({ a, layout, tall, toPixel }: Over): Box | null {
  const picked = !a.carried && layout.pieces.find((p) => p.id === a.picked);
  if (!picked) return null;
  const r = footprintOf(layout, picked);
  return boxAround([{ from: [r.x0, 0, r.z0], to: [r.x1, tall.get(picked.id) ?? 0, r.z1] }], toPixel);
}

/** The corners on the floor of `r`, as a polygon's points. */
export const cornersOf = (r: Rect, toPixel: ToPixel) =>
  [
    [r.x0, r.z0],
    [r.x1, r.z0],
    [r.x1, r.z1],
    [r.x0, r.z1],
  ]
    .map(([x, z]) => toPixel(x, 0, z).join(','))
    .join(' ');

/** On the floor, in the picture's pixels: where what is carried would stand, a kind from the panel as it would look there, also once put down until the picture has it: `drawn`, the pieces in it. */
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
  const refused = !!a.fit?.why;
  const pictures = useKindPictures();
  const put = layout.pieces.filter((p) => !drawn.has(p.id)).map((p) => ({ key: p.id, kind: kindOf(p), at: footprintOf(layout, p) }));
  if (a.ghost && a.carried && 'kind' in a.carried) put.push({ key: 'carried', kind: a.carried.kind, at: a.ghost });
  // Asked and not yet answered, it is neither green nor red.
  const tone = !a.fit ? 'fill-accent/15 stroke-accent' : refused ? 'fill-danger/30 stroke-danger' : 'fill-success/30 stroke-success';
  return (
    <g className="pointer-events-none">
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

/** Over the floor, in page pixels `scale` to a picture pixel: the picked piece outlined with its corners, its name, Rotate (for a kind
 *  that turns) and Delete above it, or under what is carried why it does not fit. `tall`: how tall each piece is drawn, in metres. */
export function ArrangeOver({ scale, ...over }: Over & { scale: number }) {
  const { a, layout, toPixel } = over;
  // Where the bar stood when Rotate was pressed: it stays there while the pointer is on it, so the turned piece's new outline moves
  // neither Rotate from under the pointer nor Delete under it.
  const [kept, setKept] = useState<{ piece: string; shift: string; at: [number, number] } | null>(null);
  // Let go, or another picked, the piece's bar goes back above it.
  if (kept && kept.piece !== a.picked) setKept(null);
  if (a.ghost && a.fit?.why) {
    const [x, y] = toPixel((a.ghost.x0 + a.ghost.x1) / 2, 0, a.ghost.z1).map((v) => v * scale);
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
  const box = pickedBox(over);
  const picked = box && layout.pieces.find((p) => p.id === a.picked);
  if (!box || !picked) return null;
  // On whole pixels, so its lines stay sharp.
  const [x, y, w, h] = [box.x, box.y, box.w, box.h].map((v) => Math.round(v * scale));
  const shift = picked.shift.join(',');
  const at: [number, number] = kept?.piece === picked.id && kept.shift === shift ? kept.at : [x + w / 2, y - 8];
  const rotate = () => {
    setKept({ piece: picked.id, shift, at });
    a.turn(picked.id);
  };
  const corners = [
    [x, y],
    [x + w, y],
    [x, y + h],
    [x + w, y + h],
  ];
  return (
    <>
      <div className="pointer-events-none absolute border border-accent" style={{ left: x, top: y, width: w, height: h }} />
      {corners.map(([cx, cy]) => (
        <span
          key={`${cx},${cy}`}
          className="pointer-events-none absolute border border-accent bg-fg"
          style={{ left: cx - (HANDLE >> 1), top: cy - (HANDLE >> 1), width: HANDLE, height: HANDLE }}
        />
      ))}
      <div
        data-no-walk
        className="absolute flex -translate-x-1/2 -translate-y-full items-center gap-0.5 rounded-md border border-border bg-bg py-0.5 pr-0.5 pl-2 text-xs"
        style={{ left: at[0], top: at[1] }}
        onPointerLeave={() => setKept(null)}
      >
        <span className="pr-1 font-medium whitespace-nowrap">{labelOf(picked.kind)}</span>
        {a.turnable(picked.id) && (
          <IconButton label="Rotate" busy={a.turning} onClick={rotate}>
            <RotateCwSquare size={14} />
          </IconButton>
        )}
        {a.removable(picked.id) && (
          <IconButton label="Delete" className="hover:text-danger" onClick={() => a.remove(picked.id)}>
            <Trash2 size={14} />
          </IconButton>
        )}
      </div>
    </>
  );
}

/** Both of Arrange's layers over the office: what is put on the floor, and the picked piece's outline and bar over it. */
export function ArrangeLayers({ a, layout, drawn, scale }: { a: Arranging; layout: OfficeLayout; drawn: Drawn; scale: number }) {
  const toPixel = drawn.ground.toPixel;
  return (
    <>
      <Layer drawn={drawn} scale={scale}>
        <ArrangeFloor a={a} layout={layout} drawn={drawn.plan.stood} toPixel={toPixel} />
      </Layer>
      <ArrangeOver a={a} layout={layout} tall={drawn.plan.tall} toPixel={toPixel} scale={scale} />
    </>
  );
}
