// What a tour stop names of an office lit and the rest dimmed, for the town's tour (Tour.tsx).
import { useRef } from 'react';
import type { Drawn } from '#src/town/office.ts';
import type { Box } from '#src/town/people.ts';
import { hull, litBoxes, SPOT_PAD, type SpotKeys } from '#src/town/lit.ts';
import type { TourShown } from '#src/town/tourView.ts';
import { useNewest, useOfficeNow } from '#src/town/spots.ts';

/** The box round all `spot` lights, null for none. */
export function useSpot({ drawn, spot }: { drawn: Drawn; spot: SpotKeys | null | undefined }): Box | null {
  const boxes = spot ? litBoxes(drawn.cast, spot) : [];
  return boxes.length ? hull(boxes) : null;
}

/** The picture dimmed all over but round each thing the tour lights, and the lawn past it (its svg draws past its edge), where the office's
 *  newest drawing has it. Between two stops each box moves from the one the last stop lit to the one this lights, as the camera does;
 *  with nothing lit on one side, the box opens out to the whole picture or closes in from it. */
export function Spotlight({ view, w, h }: { view: Pick<TourShown, 'spot' | 'from' | 'k'>; w: number; h: number }) {
  const { spot, from, k } = view;
  const hole = useRef<SVGPathElement>(null);
  const rings = useRef<(SVGRectElement | null)[]>([]);
  const count = Math.max(boxCount(spot), boxCount(from));
  const office = useOfficeNow();
  useNewest(office, (d) => {
    const padded = (keys: SpotKeys | null): Box[] =>
      keys
        ? litBoxes(d.cast, keys).map((b) => ({ x: b.x - SPOT_PAD, y: b.y - SPOT_PAD, w: b.w + 2 * SPOT_PAD, h: b.h + 2 * SPOT_PAD }))
        : [];
    const [before, after] = [padded(from), padded(spot)];
    const all: Box = { x: -w, y: -h, w: 3 * w, h: 3 * h };
    // A box one side has no pair for grows or shrinks in place.
    const at = (boxes: Box[], other: Box[], i: number): Box => {
      if (boxes[i]) return boxes[i];
      if (!boxes.length) return all;
      const { x, y, w: bw, h: bh } = other[i];
      return { x: x + bw / 2, y: y + bh / 2, w: 0, h: 0 };
    };
    const n = Math.max(before.length, after.length);
    const boxes = Array.from({ length: n }, (_, i) => {
      const [a, b] = [at(before, after, i), at(after, before, i)];
      return [a.x + (b.x - a.x) * k, a.y + (b.y - a.y) * k, a.w + (b.w - a.w) * k, a.h + (b.h - a.h) * k];
    });
    if (!hole.current) return;
    hole.current.style.display = n ? '' : 'none';
    const cuts = boxes.map(([x, y, bw, bh]) => ` M${x} ${y}v${bh}h${bw}v${-bh}Z`).join('');
    hole.current.setAttribute('d', `M${-w} ${-h}H${2 * w}V${2 * h}H${-w}Z${cuts}`);
    rings.current.forEach((ring, i) => {
      if (!ring) return;
      const box = boxes[i];
      // A ring is drawn round what is lit, once it is there or while it moves between two lit things.
      const shown = box && after[i] && (k >= 1 || before.length > 0);
      ring.style.display = shown ? '' : 'none';
      if (shown)
        for (const [name, v] of Object.entries({ x: box[0], y: box[1], width: box[2], height: box[3] })) ring.setAttribute(name, String(v));
    });
  });
  return (
    <>
      <path ref={hole} fillRule="evenodd" className="pointer-events-none fill-bg/65" />
      {Array.from({ length: count }, (_, i) => (
        <rect
          key={i}
          ref={(el) => {
            rings.current[i] = el;
          }}
          rx={4}
          strokeWidth={1.5}
          vectorEffect="non-scaling-stroke"
          className="pointer-events-none fill-none stroke-accent"
        />
      ))}
    </>
  );
}

const boxCount = (keys: SpotKeys | null) => (keys === null ? 0 : typeof keys === 'string' ? 1 : keys.length);
