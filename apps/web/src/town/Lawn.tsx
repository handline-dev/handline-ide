// The lawn an office or the city stands on, under its picture, fading round the grounds' edge (yard.ts YARD), where the grounds' last
// pieces stand: into the page, or into the lawn a walked office's pane is filled with (Inside.tsx).
import { useRef } from 'react';
import { useEvening } from '#src/town/daylight.ts';
import { EVENING_OUT, lawnAt, type RGB } from '#src/town/palette.ts';
import { useNewest, useOfficeNow } from '#src/town/spots.ts';
import { YARD } from '#src/town/yard.ts';

/** Rings of lawn from the grounds' full green out to where it is gone: each a rectangle on the ground, so seen through the camera a
 *  trapezoid, the fade as wide on the ground at the back as at the front. */
const RINGS = 12;
/** Where the lawn is gone, past the grounds' edge, in metres from the walls. */
const FADE_TO = YARD + 0.4;
/** Where the lawn starts to fade, a little inside where the grounds' pieces stop. */
const FADE_FROM = YARD - 0.6;

type ToPixel = (x: number, y: number, z: number) => readonly [number, number];

/** How far out ring `k` reaches past the walls, in metres. */
const widthOf = (k: number) => FADE_TO - ((FADE_TO - FADE_FROM) * k) / RINGS;

/** Round ground `w` by `d` metres whose top is at height `y`, seen through `toPixel`; left out, through the office's newest drawing,
 *  outside React renders. `dusk` is what evening dims it by. */
export function Lawn({ w, d, y, toPixel, dusk = EVENING_OUT }: { w: number; d: number; y: number; toPixel?: ToPixel; dusk?: RGB }) {
  const root = useRef<SVGGElement>(null);
  const ring = (seen: ToPixel, m: number) =>
    [
      [-m, -m],
      [w + m, -m],
      [w + m, d + m],
      [-m, d + m],
    ]
      .map(([x, z]) => seen(x, y, z).join(','))
      .join(' ');
  const evening = useEvening();
  const lawn = lawnAt(evening, dusk);
  const office = useOfficeNow();
  useNewest(toPixel ? null : office, ({ ground }) => {
    const rings = root.current?.querySelectorAll('polygon') ?? [];
    rings.forEach((p, k) => p.setAttribute('points', ring(ground.toPixel, k < RINGS ? widthOf(k) : FADE_FROM)));
  });
  return (
    <g ref={root} className="pointer-events-none">
      {Array.from({ length: RINGS }, (_, k) => (
        // Each ring laid over the ones outside it, so the green builds up toward the solid middle.
        <polygon key={k} points={toPixel && ring(toPixel, widthOf(k))} fill={lawn} fillOpacity={0.22} />
      ))}
      <polygon points={toPixel && ring(toPixel, FADE_FROM)} fill={lawn} />
    </g>
  );
}
