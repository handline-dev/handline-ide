// The pin panel of the piece clicked in an office (HangPanel.tsx), beside it on the picture: who looks and what they may do, and the
// changes it makes.
import { useHello, useMe } from '@handline/app-react';
import type { Office } from '@handline/client';
import { footprintOf } from '#src/town/arrange.ts';
import { HangPanel } from '#src/town/HangPanel.tsx';
import { sameLayout, type OfficeLayout } from '#src/town/offer.ts';
import { holdsOf } from '#src/town/pins.ts';
import { useHang } from '#src/town/useHang.ts';
import { useNarrow } from '#src/ui/narrow.ts';

type ToPixel = (x: number, y: number, z: number) => [number, number];

/** How high a hung thing's piece stands, in metres: the panel's top is at a board's top. */
const TOP_M = 0.95;

/** Whether `piece` of `held` is one things hang on. Not arranged yet, the office drawn is `offer`, whose ids are `held`'s only once the
 * daemon keeps that offer. The team board opens the workspace and shows no pins. */
export const hangsOn = (held: Office | null, piece: string | null, offer: OfficeLayout | null) => {
  if (offer && !sameLayout(offer, held?.layout ?? null)) return false;
  const p = piece ? held?.layout?.pieces.find((x) => x.id === piece) : null;
  return !!p && p.kind !== 'teamBoard' && holdsOf(p.kind).length > 0;
};

/** The panel of `piece` in `held`, to the right of it as the office is drawn (`toPixel`, `scale`); nothing once it is gone. */
export function Hanging({
  held,
  piece,
  people,
  toPixel,
  scale,
  onClose,
}: {
  held: Office;
  piece: string;
  people: readonly { key: string; name: string }[];
  toPixel: ToPixel;
  scale: number;
  onClose: () => void;
}) {
  const owner = useHello()?.role === 'owner';
  const me = useMe();
  const narrow = useNarrow();
  const h = useHang(held.workspace);
  const layout = held.layout;
  const p = layout?.pieces.find((x) => x.id === piece);
  if (!layout || !p) return null;
  const names = new Map(people.map((x) => [x.key, x.name]));
  const r = footprintOf(layout, p);
  const [x, y] = toPixel(r.x1, TOP_M, (r.z0 + r.z1) / 2).map((v) => v * scale);
  return (
    // Its fields keep the page's own right-click menu, not the office floor's it lies over.
    <div className="pointer-events-auto absolute z-10" style={{ left: x + 8, top: y }} onContextMenu={(e) => e.stopPropagation()}>
      <HangPanel
        piece={p}
        viewer={{ me, owner, hangs: held.may.hang && !narrow, nameOf: (k) => names.get(k) ?? k }}
        h={h}
        onClose={onClose}
      />
    </div>
  );
}
