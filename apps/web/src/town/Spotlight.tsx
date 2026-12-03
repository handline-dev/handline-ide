// One thing of an office lit and the rest dimmed, for the town's tour (Tour.tsx) and the first look at a team it made.
import { useEffect } from 'react';
import type { Founder } from '#src/town/founder.tsx';
import type { Drawn } from '#src/town/office.ts';
import type { Box } from '#src/town/people.ts';

/** Picture pixels kept clear round what is lit. */
const PAD = 12;
/** A name's height, in picture pixels, under its top. */
const NAME_H = 10;

/** What `spot` names in the drawing (a person's key, or `mine` for the founder's desk): its figure and desk as one box, and where the
 *  founder stands by it. */
function litOf(drawn: Drawn, spot: string): { box: Box; at: [number, number] } | null {
  const { cast } = drawn;
  if (spot === 'mine') return cast.mine ? { box: cast.mine, at: cast.mine.at } : null;
  // Where the person is: its figure and what a click on it takes (its desk where it sits); not a desk it has left.
  const own = cast.spots.filter((s) => s.person.key === spot);
  const parts: Box[] = [...cast.figures.filter((f) => f.person.key === spot).map((f) => f.box), ...own];
  // Where the founder stands by it: beside its spot, else beside its desk.
  const at = (own[0] ?? cast.desks.find((s) => s.person.key === spot))?.at;
  if (!parts.length || !at) return null;
  const [x0, y0] = [Math.min(...parts.map((p) => p.x)), Math.min(...parts.map((p) => p.y))];
  const name = cast.names.find((n) => n.person.key === spot);
  // A name over its sitter has its bottom at y, and room for a second line above.
  const top = name?.up ? Math.min(y0, name.y - 2 * NAME_H) : y0;
  const [x1, y1] = [
    Math.max(...parts.map((p) => p.x + p.w)),
    Math.max(...parts.map((p) => p.y + p.h), name && !name.up ? name.y + NAME_H : 0),
  ];
  return { box: { x: x0, y: top, w: x1 - x0, h: y1 - top }, at };
}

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
  const lit = spot ? litOf(drawn, spot) : null;
  const to = walk ? lit?.at.join(',') : undefined;
  useEffect(() => {
    if (to) founder.go(to.split(',').map(Number) as [number, number]);
  }, [to, founder]);
  return lit?.box ?? null;
}

/** The picture dimmed all over but round `box`, and the lawn past it (its svg draws past its edge). */
export function Spotlight({ box, w, h }: { box: Box; w: number; h: number }) {
  const [x, y, bw, bh] = [box.x - PAD, box.y - PAD, box.w + 2 * PAD, box.h + 2 * PAD];
  return (
    <path
      d={`M${-w} ${-h}H${2 * w}V${2 * h}H${-w}Z M${x} ${y}v${bh}h${bw}v${-bh}Z`}
      fillRule="evenodd"
      className="pointer-events-none fill-fg/50 transition-all duration-300"
    />
  );
}
