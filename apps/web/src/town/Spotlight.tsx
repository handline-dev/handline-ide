// What a tour stop names of an office lit and the rest dimmed, for the town's tour (Tour.tsx).
import { useRef } from 'react';
import type { Drawn } from '#src/town/office.ts';
import type { Box } from '#src/town/people.ts';
import { hull, litBoxes, SPOT_PAD, type SpotKeys } from '#src/town/lit.ts';
import { useNewest, useOfficeNow } from '#src/town/spots.ts';

/** The box round all `spot` lights, null for none. */
export function useSpot({ drawn, spot }: { drawn: Drawn; spot: SpotKeys | null | undefined }): Box | null {
  const boxes = spot ? litBoxes(drawn.cast, spot) : [];
  return boxes.length ? hull(boxes) : null;
}

/** The picture dimmed all over but round each thing `spot` lights, and the lawn past it (its svg draws past its edge), where the office's
 *  newest drawing has it. */
export function Spotlight({ spot, w, h }: { spot: SpotKeys; w: number; h: number }) {
  const hole = useRef<SVGPathElement>(null);
  const rings = useRef<(SVGRectElement | null)[]>([]);
  const count = typeof spot === 'string' ? 1 : spot.length;
  const office = useOfficeNow();
  useNewest(office, (d) => {
    const boxes = litBoxes(d.cast, spot).map((b) => [b.x - SPOT_PAD, b.y - SPOT_PAD, b.w + 2 * SPOT_PAD, b.h + 2 * SPOT_PAD]);
    if (!hole.current) return;
    hole.current.style.display = boxes.length ? '' : 'none';
    const cuts = boxes.map(([x, y, bw, bh]) => ` M${x} ${y}v${bh}h${bw}v${-bh}Z`).join('');
    hole.current.setAttribute('d', `M${-w} ${-h}H${2 * w}V${2 * h}H${-w}Z${cuts}`);
    rings.current.forEach((ring, i) => {
      if (!ring) return;
      const box = boxes[i];
      ring.style.display = box ? '' : 'none';
      if (box)
        for (const [k, v] of Object.entries({ x: box[0], y: box[1], width: box[2], height: box[3] })) ring.setAttribute(k, String(v));
    });
  });
  return (
    <>
      <path ref={hole} fillRule="evenodd" className="pointer-events-none fill-bg/65 transition-all duration-300" />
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
