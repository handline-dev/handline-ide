// One thing of an office lit and the rest dimmed, for the town's tour (Tour.tsx).
import { useRef } from 'react';
import type { Drawn } from '#src/town/office.ts';
import type { Box } from '#src/town/people.ts';
import { litOf, SPOT_PAD } from '#src/town/lit.ts';
import { useNewest, useOfficeNow } from '#src/town/spots.ts';

/** The box `spot` lights, null for none. */
export function useSpot({ drawn, spot }: { drawn: Drawn; spot: string | null | undefined }): Box | null {
  return (spot ? litOf(drawn.cast, spot) : null)?.box ?? null;
}

/** The picture dimmed all over but round what `spot` lights, and the lawn past it (its svg draws past its edge), where the office's newest
 *  drawing has it. */
export function Spotlight({ spot, w, h }: { spot: string; w: number; h: number }) {
  const hole = useRef<SVGPathElement>(null);
  const ring = useRef<SVGRectElement>(null);
  const office = useOfficeNow();
  useNewest(office, (d) => {
    const box = litOf(d.cast, spot)?.box;
    if (!hole.current || !ring.current) return;
    hole.current.style.display = ring.current.style.display = box ? '' : 'none';
    if (!box) return;
    const [x, y, bw, bh] = [box.x - SPOT_PAD, box.y - SPOT_PAD, box.w + 2 * SPOT_PAD, box.h + 2 * SPOT_PAD];
    hole.current.setAttribute('d', `M${-w} ${-h}H${2 * w}V${2 * h}H${-w}Z M${x} ${y}v${bh}h${bw}v${-bh}Z`);
    for (const [k, v] of Object.entries({ x, y, width: bw, height: bh })) ring.current.setAttribute(k, String(v));
  });
  return (
    <>
      <path ref={hole} fillRule="evenodd" className="pointer-events-none fill-bg/65 transition-all duration-300" />
      <rect ref={ring} rx={4} strokeWidth={1.5} vectorEffect="non-scaling-stroke" className="pointer-events-none fill-none stroke-accent" />
    </>
  );
}
