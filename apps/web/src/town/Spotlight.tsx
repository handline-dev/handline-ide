// One thing of an office lit and the rest dimmed, for the town's tour (Tour.tsx) and the first look at a team it made.
import { useEffect } from 'react';
import type { Founder } from '#src/town/founder.tsx';
import type { Drawn } from '#src/town/office.ts';
import type { Box } from '#src/town/people.ts';
import { litOf, SPOT_PAD } from '#src/town/lit.ts';

/** The box `spot` lights, null for none; when `walk`, the founder walks to it each time `spot` changes, so a view that follows the founder
 *  brings it in. */
export function useSpot({
  drawn,
  founder,
  spot,
  walk,
}: {
  drawn: Drawn;
  founder: Founder;
  spot: string | null | undefined;
  walk: boolean;
}): Box | null {
  const lit = spot ? litOf(drawn.cast, spot) : null;
  const to = walk ? lit?.at.join(',') : undefined;
  useEffect(() => {
    if (to) founder.go(to.split(',').map(Number) as [number, number]);
  }, [to, founder]);
  return lit?.box ?? null;
}

/** The picture dimmed all over but round `box`, and the lawn past it (its svg draws past its edge). */
export function Spotlight({ box, w, h }: { box: Box; w: number; h: number }) {
  const [x, y, bw, bh] = [box.x - SPOT_PAD, box.y - SPOT_PAD, box.w + 2 * SPOT_PAD, box.h + 2 * SPOT_PAD];
  return (
    <>
      <path
        d={`M${-w} ${-h}H${2 * w}V${2 * h}H${-w}Z M${x} ${y}v${bh}h${bw}v${-bh}Z`}
        fillRule="evenodd"
        className="pointer-events-none fill-bg/65 transition-all duration-300"
      />
      <rect
        x={x}
        y={y}
        width={bw}
        height={bh}
        rx={4}
        strokeWidth={1.5}
        vectorEffect="non-scaling-stroke"
        className="pointer-events-none fill-none stroke-accent"
      />
    </>
  );
}
