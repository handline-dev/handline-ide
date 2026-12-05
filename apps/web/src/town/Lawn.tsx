// The lawn an office or the city stands on, under its picture, fading round the grounds' edge (yard.ts YARD), where the grounds' last
// pieces stand: into the page, or into the lawn a walked office's pane is filled with (Inside.tsx).
import { LAWN } from '#src/town/palette.ts';
import { YARD } from '#src/town/yard.ts';

/** Rings of lawn from the grounds' full green out to where it is gone: each a rectangle on the ground, so seen through the camera a
 *  trapezoid, the fade as wide on the ground at the back as at the front. */
const RINGS = 12;
/** Where the lawn is gone, past the grounds' edge, in metres from the walls. */
const FADE_TO = YARD + 0.4;
/** Where the lawn starts to fade, a little inside where the grounds' pieces stop. */
const FADE_FROM = YARD - 0.6;

/** Round ground `w` by `d` metres whose top is at height `y`. */
export function Lawn({
  w,
  d,
  y,
  toPixel,
}: {
  w: number;
  d: number;
  y: number;
  toPixel: (x: number, y: number, z: number) => readonly [number, number];
}) {
  const ring = (m: number) =>
    [
      [-m, -m],
      [w + m, -m],
      [w + m, d + m],
      [-m, d + m],
    ]
      .map(([x, z]) => toPixel(x, y, z).join(','))
      .join(' ');
  return (
    <g className="pointer-events-none">
      {Array.from({ length: RINGS }, (_, k) => (
        // Each ring laid over the ones outside it, so the green builds up toward the solid middle.
        <polygon key={k} points={ring(FADE_TO - ((FADE_TO - FADE_FROM) * k) / RINGS)} fill={LAWN} fillOpacity={0.22} />
      ))}
      <polygon points={ring(FADE_FROM)} fill={LAWN} />
    </g>
  );
}
